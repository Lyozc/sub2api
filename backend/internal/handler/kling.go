package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Listing is scoped to the caller's group and the models its relays currently expose.
func (h *OpenAIGatewayHandler) KlingModels(c *gin.Context) {
	data := []gin.H{}
	if key, ok := middleware.GetAPIKeyFromContext(c); ok && key != nil && key.Group != nil && key.GroupID != nil {
		models, err := h.gatewayService.KlingGroupModels(c.Request.Context(), *key.GroupID)
		if err != nil {
			h.errorResponse(c, 503, "kling_catalog_unavailable", "Kling model discovery unavailable")
			return
		}
		for _, m := range models {
			if key.Group.ModelAllowlist.Allows(m.ID) {
				data = append(data, gin.H{"id": m.ID, "type": m.Type, "object": "model", "owned_by": "kling", "capabilities": m.Capabilities})
			}
		}
	} else {
		for _, id := range service.DefaultKlingModelIDs() {
			data = append(data, gin.H{"id": id, "object": "model", "owned_by": "kling"})
		}
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": data})
}

// KlingSubmit forwards a traditional or Kling 4.0 generation request.
func (h *OpenAIGatewayHandler) KlingSubmit(c *gin.Context, endpoint service.KlingEndpoint) {
	body, err := readKlingJSONObject(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": "request body must be valid JSON"}})
		return
	}
	model := service.KlingRequestModel(body)
	if service.IsKling45Model(model) {
		model = service.KlingModel45
	}
	switch endpoint {
	case service.KlingEndpointImage4Generation:
		model = "kling-image-v4_0"
	case service.KlingEndpointFlashText, service.KlingEndpointFlashImage, service.KlingEndpointFlashOmni:
		model = "kling-v4-flash"
	case service.KlingEndpointKling4Text, service.KlingEndpointKling4Image, service.KlingEndpointKling4Omni:
		model = "kling-4.0"
	case service.KlingEndpointKling45Text, service.KlingEndpointKling45Image, service.KlingEndpointKling45Draft, service.KlingEndpointDraftToVideo:
		model = service.KlingModel45
	case service.KlingEndpointMotion:
		if model != "kling-v3" && model != "kling-v2-6" {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "motion control supports kling-v3 or kling-v2-6")
			return
		}
	case service.KlingEndpointImageEdit, service.KlingEndpointImagesGeneration:
		if model == "" {
			model = "kling-v3"
		}
	default:
		if model == "" {
			model = "kling-v1"
		}
	}
	h.handleKling(c, endpoint, "", body, model)
}

// KlingQuery retrieves a traditional or Kling 4.0 task.
func (h *OpenAIGatewayHandler) KlingQuery(c *gin.Context, endpoint service.KlingEndpoint) {
	taskID := strings.TrimSpace(c.Param("task_id"))
	if taskID == "" {
		ids := strings.Split(c.Query("task_ids"), ",")
		if len(ids) > 1 && endpoint == service.KlingEndpointQueryKling4 {
			h.klingBatchQuery(c, ids)
			return
		}
		taskID = strings.TrimSpace(ids[0])
	}
	if taskID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": "task_id is required"}})
		return
	}
	h.handleKling(c, endpoint, taskID, nil, "")
}

func (h *OpenAIGatewayHandler) handleKling(c *gin.Context, endpoint service.KlingEndpoint, taskID string, body []byte, model string) {
	h.handleKlingResponse(c, endpoint, taskID, body, model, "")
}

func (h *OpenAIGatewayHandler) handleKlingResponse(c *gin.Context, endpoint service.KlingEndpoint, taskID string, body []byte, model, responseMode string) {
	apiKey, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"type": "authentication_error", "message": "Invalid API key"}})
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"type": "api_error", "message": "User context not found"}})
		return
	}
	if apiKey.Group != nil && !service.GroupAllowsImageGeneration(apiKey.Group) {
		h.errorResponse(c, http.StatusForbidden, "permission_error", service.ImageGenerationPermissionMessage())
		return
	}
	ctx := klingCaller(c.Request.Context(), apiKey, subject.UserID)
	isResource := endpoint == service.KlingEndpointElements
	isCreation := !strings.HasPrefix(string(endpoint), "query") && !isResource
	var elementRelay int64
	libraryMotion := endpoint == service.KlingEndpointMotion && gjson.GetBytes(body, "motion_id").Exists()
	if isResource || hasKlingElementRefs(body) || libraryMotion {
		var err error
		elementRelay, err = h.gatewayService.SingleKlingElementRelay(ctx, apiKey.GroupID)
		if err != nil {
			h.errorResponse(c, http.StatusServiceUnavailable, "kling_element_relay_unavailable", "Library operations require one configured Kling relay in this group")
			return
		}
	}
	reqLog := requestLogger(
		c,
		"handler.openai_gateway.kling",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
		zap.String("endpoint", string(endpoint)),
		zap.String("model", model),
	)
	var usage service.KlingRequestUsage
	var boundSelection *service.AccountSelectionResult
	if isCreation {
		if len(body) > 0 {
			if decision := h.checkSecurityAudit(c, reqLog, apiKey, subject, service.ContentModerationProtocolOpenAIImages, model, body); decision != nil && !decision.AllowNextStage {
				h.openAISecurityAuditError(c, decision)
				return
			}
		}
		if apiKey.Group != nil && !apiKey.Group.ModelAllowlist.Allows(model) && (model != "kling-4.0" || !apiKey.Group.ModelAllowlist.Allows("kling-v4")) {
			h.errorResponse(c, http.StatusNotFound, "model_not_allowed", "Requested Kling model is not available for this group")
			return
		}
		var err error
		if elementRelay != 0 {
			boundSelection, err = h.selectKlingAccount(ctx, apiKey, subject.UserID, "", model)
			if err != nil || boundSelection == nil || boundSelection.Account == nil {
				h.errorResponse(c, 503, "kling_no_eligible_account", "No eligible Kling relay")
				return
			}
			if boundSelection.ReleaseFunc != nil {
				defer boundSelection.ReleaseFunc()
			}
			if boundSelection.Account.ID != elementRelay {
				h.errorResponse(c, 503, "kling_element_relay_unavailable", "Library relay unavailable")
				return
			}
			ctx, err = h.gatewayService.KlingMediaContext(ctx, boundSelection.Account, body, libraryMotion)
			if err != nil {
				h.errorResponse(c, 400, "invalid_reference_media", err.Error())
				return
			}
		}
		usage, err = service.PrepareKlingUsage(ctx, endpoint, model, body)
		if err == nil {
			// video2api must render the tier that is checked and billed.
			body, err = service.KlingForwardBody(endpoint, model, body, usage)
		}
		if err != nil {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", err.Error())
			return
		}
		if usage.ImageInputSize == "8K" && !h.gatewayService.Kling8KPriceConfigured(ctx, apiKey) {
			h.errorResponse(c, http.StatusBadRequest, "kling_8k_price_required", "Configure an 8K image price or a legacy 4K+ price before using Kling 8K")
			return
		}
		if usage.VideoCount > 0 {
			usage.BillingModel = h.gatewayService.KlingVideoBillingModel(ctx, apiKey, model, body)
			// Never bill a guessed price: refuse tiers that no group price or
			// pricing rule covers instead of charging the default video price.
			if !h.gatewayService.KlingVideoPriceConfigured(ctx, apiKey, usage.BillingModel, usage.VideoResolution) {
				resolution := service.NormalizeVideoBillingResolutionOrDefault(usage.VideoResolution)
				h.errorResponse(c, http.StatusBadRequest, "kling_video_price_required", fmt.Sprintf("No video price is configured for %s at %s. Configure one before using it", usage.BillingModel, resolution))
				return
			}
		}
		if service.IsKlingDraftEndpoint(endpoint) {
			var ok bool
			boundSelection, usage.VideoSeconds, ok = h.prepareKlingDraft(ctx, c, apiKey, subject, body)
			if !ok {
				return
			}
			if boundSelection.ReleaseFunc != nil {
				defer boundSelection.ReleaseFunc()
			}
		}
		subscription, _ := middleware.GetSubscriptionFromContext(c)
		kind := service.InflightEstimateVideo
		units := usage.VideoCount
		if usage.ImageCount > 0 {
			kind = service.InflightEstimateImage
			units = usage.ImageCount
		}
		inflightDone, err := reserveInflightBalance(c, h.billingCacheService, h.gatewayService, apiKey, subscription, service.InflightEstimateRequest{
			Model: usage.BillingModel, BodyBytes: len(body), Kind: kind, Units: units, VideoResolution: usage.VideoResolution, VideoDurationSeconds: usage.VideoSeconds,
		})
		if err != nil {
			status, code, message, retryAfter := billingErrorDetails(err)
			if retryAfter > 0 {
				c.Header("Retry-After", strconv.Itoa(retryAfter))
			}
			h.errorResponse(c, status, code, message)
			return
		}
		defer inflightDone()
	}
	selection := boundSelection
	if selection == nil {
		selectionID := taskID
		if isResource {
			selectionID = ""
		}
		var err error
		selection, err = h.selectKlingAccount(ctx, apiKey, subject.UserID, selectionID, model)
		if err != nil || selection == nil || selection.Account == nil {
			if taskID != "" {
				c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"type": "not_found_error", "message": "Video request not found"}})
				return
			}
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"type": "kling_no_eligible_account", "message": "No eligible Kling accounts"}})
			return
		}
		if selection.ReleaseFunc != nil {
			defer selection.ReleaseFunc()
		}
	}
	account := selection.Account
	if isCreation && rejectSelectedAccountIfModerated(c, account.ID, nil, h.openAISecurityAuditError) {
		return
	}
	if elementRelay != 0 && account.ID != elementRelay {
		h.errorResponse(c, http.StatusServiceUnavailable, "kling_element_relay_unavailable", "Element library relay is unavailable")
		return
	}
	if isCreation || isResource && c.Request.Method == http.MethodPost {
		if key := c.GetHeader("Idempotency-Key"); key != "" {
			// Multiple gateway users may share one relay credential. Scope their
			// caller-provided keys before crossing that credential boundary.
			hash := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s", apiKey.ID, account.ID, key)))
			ctx = service.WithKlingSubmissionKey(ctx, fmt.Sprintf("sub2api-%x", hash))
		}
	}
	responseContext := c
	if responseMode != "" {
		responseContext = nil
	}
	// A client that disconnects must not abandon a submission that video2api
	// still completes and Kling still charges.
	submitCtx := ctx
	if isCreation {
		var cancel context.CancelFunc
		submitCtx, cancel = h.gatewayService.KlingSubmissionContext(ctx)
		defer cancel()
	}
	result, forwardErr := h.gatewayService.ForwardKling(submitCtx, responseContext, account, endpoint, taskID, body)
	if forwardErr == nil && responseMode == "content" {
		forwardErr = h.gatewayService.ForwardKlingStudioContent(ctx, c, result)
	}
	if forwardErr != nil {
		if c.Writer.Written() {
			return
		}
		var klingErr *service.KlingUpstreamError
		if errors.As(forwardErr, &klingErr) {
			studioID := ""
			if id := klingErr.SubmissionTaskID(); isCreation && id != "" {
				if responseMode == "unified_image" {
					// As on success: the receipt bills once a lookup sees the image.
					h.bindKlingImage(c, apiKey, account, &service.KlingTaskResult{TaskID: id}, model, body, usage)
					return
				}
				h.keepKlingSubmission(submitCtx, c, apiKey, subject, account, model, id, klingErr.SubmissionReceipt()["submission_state"], usage)
				if responseMode == "studio" || responseMode == "unified" {
					studioID = service.KlingStudioTaskID(endpoint, id)
				}
			}
			c.JSON(klingErr.StatusCode, klingUpstreamErrorBody(klingErr, studioID))
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"type": "upstream_error", "message": forwardErr.Error()}})
		return
	}
	if result == nil || isResource {
		return
	}
	if !isCreation && service.NormalizeKlingStatus(result.Status) == "succeed" {
		h.settleKlingPendingBilling(c, apiKey, subject, account, taskID)
	}
	if responseMode == "unified_image" && isCreation {
		h.bindKlingImage(c, apiKey, account, result, model, body, usage)
		return
	}
	if isCreation {
		h.bindKlingSubmission(submitCtx, c, apiKey, subject, account, model, result, usage)
	}

	if responseMode == "studio" || responseMode == "unified" {
		if result.TaskID == "" {
			result.TaskID = taskID
		}
		reply := service.KlingStudioResponse(endpoint, result)
		if responseMode == "unified" {
			reply["provider"] = service.PlatformKling
			if reply["status"] == "pending" {
				reply["status"] = "queued"
			}
		}
		if !strings.HasPrefix(string(endpoint), "query") && result.VideoCount > 0 {
			reply["billable_duration_seconds"] = result.DurationSeconds * result.VideoCount
		}
		c.JSON(http.StatusOK, reply)
	}
}

func (h *OpenAIGatewayHandler) selectKlingAccount(ctx context.Context, apiKey *service.APIKey, userID int64, taskID, model string) (*service.AccountSelectionResult, error) {
	if taskID != "" {
		accountID, err := h.gatewayService.ResolveGrokMediaVideoRequestAccount(ctx, apiKey.GroupID, taskID, userID, apiKey.ID)
		if err != nil || accountID <= 0 {
			return nil, service.ErrNoAvailableAccounts
		}
		hash := service.GrokMediaVideoRequestSessionHashV2(taskID, userID)
		selection, _, selectErr := h.gatewayService.SelectMediaVideoRequestAccount(ctx, apiKey.GroupID, hash, accountID, model, service.PlatformKling)
		if selectErr != nil {
			return nil, selectErr
		}
		if selection == nil || selection.Account == nil || selection.Account.ID != accountID {
			if selection != nil && selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			return nil, service.ErrNoAvailableAccounts
		}
		return selection, nil
	}
	hash := service.GrokMediaVideoRequestSessionHashV2(taskID, userID)
	selection, _, err := h.gatewayService.SelectAccountWithSchedulerForCapability(
		ctx, apiKey.GroupID, "", hash, model, nil,
		service.OpenAIUpstreamTransportHTTPSSE, service.OpenAIEndpointCapabilityGrokMediaGeneration,
		false, false, false, service.PlatformKling,
	)
	return selection, err
}

func (h *OpenAIGatewayHandler) recordKlingUsage(c *gin.Context, apiKey *service.APIKey, subject middleware.AuthSubject, account *service.Account, model, taskID string, result *service.KlingTaskResult, usage service.KlingRequestUsage) {
	if h == nil || h.gatewayService == nil || apiKey == nil || apiKey.User == nil || result == nil {
		return
	}
	duration := result.DurationSeconds
	if duration <= 0 {
		duration = 5
	}
	forward := &service.OpenAIForwardResult{ResponseID: result.TaskID, RequestID: result.TaskID, Model: model, BillingModel: usage.BillingModel, ImageInputSize: usage.ImageInputSize, ImageCount: result.ImageCount, VideoCount: result.VideoCount, VideoResolution: usage.VideoResolution, VideoDurationSeconds: duration, ImageEndpoint: result.ImageCount > 0}
	if taskID != "" {
		forward.RequestID = taskID
	}
	// Bill an image task once, like video tasks: a retry with the same
	// Idempotency-Key replays the task, and a status query settles an unknown
	// submission of the same task.
	if forward.ImageCount > 0 && forward.RequestID != "" {
		forward.RequestID = "kling-image:" + forward.RequestID
	}
	inboundEndpoint := GetInboundEndpoint(c)
	upstreamEndpoint := GetUpstreamEndpoint(c, account.Platform)
	userAgent := c.GetHeader("User-Agent")
	ipAddress := c.ClientIP()
	h.submitOpenAIUsageRecordTask(c.Request.Context(), forward, func(ctx context.Context) {
		_ = h.gatewayService.RecordUsage(ctx, &service.OpenAIRecordUsageInput{
			Result: forward, APIKey: apiKey, User: apiKey.User, Account: account,
			InboundEndpoint: inboundEndpoint, UpstreamEndpoint: upstreamEndpoint,
			UserAgent: userAgent, IPAddress: ipAddress,
			RequestPayloadHash: service.HashUsageRequestPayload([]byte(firstNonEmptyString(model, taskID))),
			APIKeyService:      h.apiKeyService, QuotaPlatform: service.QuotaPlatform(ctx, apiKey),
		})
	})
}

// bindKlingSubmission binds an accepted task to its relay account so status
// queries reach it, and bills it, because Kling charges an accepted
// generation request once. The submit response only contains a task id, so
// the billable units come from the request.
func (h *OpenAIGatewayHandler) bindKlingSubmission(ctx context.Context, c *gin.Context, apiKey *service.APIKey, subject middleware.AuthSubject, account *service.Account, model string, result *service.KlingTaskResult, usage service.KlingRequestUsage) {
	if result.TaskID != "" {
		_ = h.gatewayService.BindMediaVideoRequestAccountFor(ctx, apiKey.GroupID, result.TaskID, subject.UserID, apiKey.ID, account.ID, service.KlingVideoBindingTTL(usage))
	}
	result.ImageCount = usage.ImageCount
	result.VideoCount = usage.VideoCount
	result.DurationSeconds = usage.VideoSeconds
	h.recordKlingUsage(c, apiKey, subject, account, model, "", result, usage)
}

// keepKlingSubmission handles a submit error that still names a task: Kling
// accepted it (accepted) or may have (submission_unknown). Both are bound
// like a success, so status queries reach the task. An accepted task is
// charged by Kling and is billed now. An unknown outcome is billed only when a
// later status query by the same API key shows that the task succeeded.
func (h *OpenAIGatewayHandler) keepKlingSubmission(ctx context.Context, c *gin.Context, apiKey *service.APIKey, subject middleware.AuthSubject, account *service.Account, model, taskID, state string, usage service.KlingRequestUsage) {
	if state == service.KlingSubmissionAccepted {
		h.bindKlingSubmission(ctx, c, apiKey, subject, account, model, &service.KlingTaskResult{TaskID: taskID}, usage)
		return
	}
	_ = h.gatewayService.BindMediaVideoRequestAccountFor(ctx, apiKey.GroupID, taskID, subject.UserID, apiKey.ID, account.ID, service.KlingVideoBindingTTL(usage))
	if err := h.gatewayService.StoreKlingPendingBilling(ctx, taskID, subject.UserID, apiKey.ID, service.KlingPendingBilling{Model: model, Usage: usage}); err != nil {
		// Without the snapshot no status query can bill this task.
		requestLogger(c, "handler.openai_gateway.kling").Warn("kling.unknown_submission_unbilled",
			zap.String("task_id", taskID), zap.Int64("api_key_id", apiKey.ID), zap.Error(err))
	}
}

// settleKlingPendingBilling bills an unknown submission the first time a
// status query shows that its task succeeded.
func (h *OpenAIGatewayHandler) settleKlingPendingBilling(c *gin.Context, apiKey *service.APIKey, subject middleware.AuthSubject, account *service.Account, taskID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 10*time.Second)
	defer cancel()
	pending, err := h.gatewayService.ClaimKlingPendingBilling(ctx, taskID, subject.UserID, apiKey.ID)
	if err != nil || pending == nil {
		return
	}
	usage := pending.Usage
	result := &service.KlingTaskResult{TaskID: taskID, ImageCount: usage.ImageCount, VideoCount: usage.VideoCount, DurationSeconds: usage.VideoSeconds}
	h.recordKlingUsage(c, apiKey, subject, account, pending.Model, taskID, result, usage)
}

// prepareKlingDraft finds the relay account that made a draft and the draft's
// duration. The upgrade must run on that account, and Kling bills the final
// video for the draft's duration, so both are needed before reserving balance.
func (h *OpenAIGatewayHandler) prepareKlingDraft(ctx context.Context, c *gin.Context, apiKey *service.APIKey, subject middleware.AuthSubject, body []byte) (*service.AccountSelectionResult, int, bool) {
	draftID, sourceID, err := service.KlingDraftSourceTaskID(body)
	if err != nil {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, 0, false
	}
	selection, err := h.selectKlingAccount(ctx, apiKey, subject.UserID, sourceID, "")
	if err != nil || selection == nil || selection.Account == nil {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Draft source task not found")
		return nil, 0, false
	}
	source, err := h.gatewayService.ForwardKling(ctx, nil, selection.Account, service.KlingEndpointQueryVideoTask, sourceID, nil)
	seconds, found := 0, false
	if err == nil && source != nil {
		seconds, found = service.KlingDraftDurationSeconds(source.RawTask, draftID)
		// The lookup is a status query by the same caller: it settles an
		// unknown submission of the source like any other query.
		if service.NormalizeKlingStatus(source.Status) == "succeed" {
			h.settleKlingPendingBilling(c, apiKey, subject, selection.Account, sourceID)
		}
	}
	if found {
		return selection, seconds, true
	}
	if selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
	var upstream *service.KlingUpstreamError
	switch {
	case errors.As(err, &upstream):
		c.JSON(upstream.StatusCode, klingUpstreamErrorBody(upstream, ""))
	case err != nil:
		h.errorResponse(c, http.StatusBadGateway, "upstream_error", "Draft source task lookup failed")
	default:
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "draft_id does not name a finished output of its source task")
	}
	return nil, 0, false
}

// klingUpstreamErrorBody relays an upstream error with video2api's submission
// receipt, so callers keep the task id of an accepted or unknown submission
// instead of submitting it again. Workbench and /v1/videos callers look tasks
// up by their studio id, which the receipt then carries as id.
func klingUpstreamErrorBody(err *service.KlingUpstreamError, studioID string) gin.H {
	body := gin.H{"type": "kling_upstream_error", "code": err.Code, "message": err.Message}
	if receipt := err.SubmissionReceipt(); receipt != nil {
		if studioID != "" {
			receipt["id"] = studioID
		}
		body["data"] = receipt
	}
	return gin.H{"error": body}
}

var localKlingElementID = regexp.MustCompile(`^el-[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

func hasKlingElementRefs(body []byte) bool {
	if gjson.GetBytes(body, "elements").Exists() {
		return true
	}
	for _, item := range gjson.GetBytes(body, "contents").Array() {
		if item.Get("type").String() == "element" {
			return true
		}
	}
	return false
}

func (h *OpenAIGatewayHandler) KlingElements(c *gin.Context) {
	id := c.Param("element_id")
	if id != "" && !localKlingElementID.MatchString(id) {
		h.errorResponse(c, http.StatusBadRequest, "invalid_element_id", "Invalid element ID")
		return
	}
	var body []byte
	if c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPatch {
		var err error
		body, err = readKlingJSONObject(c.Request.Body)
		if err != nil {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "request body must be a JSON object")
			return
		}
		if source := gjson.GetBytes(body, "video"); source.Exists() {
			if source.Type != gjson.String || service.ValidateKlingElementVideo(c.Request.Context(), source.String()) != nil {
				h.errorResponse(c, 400, "invalid_reference_video", "Cannot verify video element duration")
				return
			}
		}
	}
	h.handleKling(c, service.KlingEndpointElements, id, body, "")
}

// Combined queries can span relay credentials. Resolve every task against the
// requesting user's key before forwarding, and publish only a complete result.
func (h *OpenAIGatewayHandler) klingBatchQuery(c *gin.Context, ids []string) {
	if len(ids) > 100 {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "at most 100 task IDs per query")
		return
	}
	key, ok := middleware.GetAPIKeyFromContext(c)
	subject, auth := middleware.GetAuthSubjectFromContext(c)
	if !ok || key == nil || !auth {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	if key.Group != nil && !service.GroupAllowsImageGeneration(key.Group) {
		h.errorResponse(c, http.StatusForbidden, "permission_error", service.ImageGenerationPermissionMessage())
		return
	}
	rows := make([]json.RawMessage, 0, len(ids))
	cache := make(map[string]json.RawMessage, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "task ID must be nonempty")
			return
		}
		if row, found := cache[id]; found {
			rows = append(rows, row)
			continue
		}
		row, err := h.klingBatchQueryItem(c, key, subject, id)
		if err != nil {
			var upstream *service.KlingUpstreamError
			if errors.As(err, &upstream) {
				c.JSON(upstream.StatusCode, klingUpstreamErrorBody(upstream, ""))
			} else if errors.Is(err, service.ErrNoAvailableAccounts) {
				h.errorResponse(c, http.StatusNotFound, "not_found_error", "Video request not found")
			} else {
				h.errorResponse(c, http.StatusBadGateway, "upstream_error", "Kling task lookup failed")
			}
			return
		}
		rows = append(rows, row)
		cache[id] = row
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "", "request_id": uuid.NewString(), "data": rows})
}

func (h *OpenAIGatewayHandler) klingBatchQueryItem(c *gin.Context, key *service.APIKey, subject middleware.AuthSubject, id string) (json.RawMessage, error) {
	ctx := c.Request.Context()
	selection, err := h.selectKlingAccount(ctx, key, subject.UserID, id, "")
	if err != nil || selection == nil || selection.Account == nil {
		return nil, service.ErrNoAvailableAccounts
	}
	if selection.ReleaseFunc != nil {
		defer selection.ReleaseFunc()
	}
	result, err := h.gatewayService.ForwardKling(klingCaller(ctx, key, subject.UserID), nil, selection.Account, service.KlingEndpointQueryKling4, id, nil)
	if err != nil {
		return nil, err
	}
	if result == nil || result.TaskID != id || !json.Valid(result.RawTask) {
		return nil, errors.New("unexpected upstream task result")
	}
	if result.Status == "succeed" {
		h.settleKlingPendingBilling(c, key, subject, selection.Account, id)
	}
	return result.RawTask, nil
}

func klingCaller(ctx context.Context, apiKey *service.APIKey, userID int64) context.Context {
	gid := int64(0)
	if apiKey.GroupID != nil {
		gid = *apiKey.GroupID
	}
	caller := sha256.Sum256([]byte(fmt.Sprintf("sub2api:%d:%d:%d", userID, apiKey.ID, gid)))
	return service.WithKlingCaller(ctx, fmt.Sprintf("%x", caller))
}

// Both billing and the relay consume the same JSON object, including nested
// settings. UseNumber avoids rounding identifiers or numeric limits on re-encode.
func readKlingJSONObject(r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if !json.Valid(raw) {
		return nil, errors.New("invalid JSON")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var body map[string]any
	if err := decoder.Decode(&body); err != nil || body == nil {
		return nil, errors.New("expected a JSON object")
	}
	return json.Marshal(body)
}
