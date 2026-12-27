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

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// KlingModels exposes the stable model catalog accepted by kling-multi.
func (h *OpenAIGatewayHandler) KlingModels(c *gin.Context) {
	models := service.DefaultKlingModelIDs()
	if key, ok := middleware.GetAPIKeyFromContext(c); ok && key != nil && key.Group != nil && key.Group.ModelAllowlistEnabled() {
		models = key.Group.ModelAllowlist.FilterForListing(models)
	}
	data := make([]gin.H, 0, len(models))
	for _, model := range models {
		data = append(data, gin.H{"id": model, "object": "model", "owned_by": "kling"})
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
	switch endpoint {
	case service.KlingEndpointImage4Generation:
		model = "kling-image-v4_0"
	case service.KlingEndpointFlashText, service.KlingEndpointFlashImage, service.KlingEndpointFlashOmni:
		model = "kling-v4-flash"
	case service.KlingEndpointKling4Text, service.KlingEndpointKling4Image, service.KlingEndpointKling4Omni:
		model = "kling-4.0"
	case service.KlingEndpointMotion:
		if model != "kling-v3" && model != "kling-v2-6" {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "motion control supports kling-v3 or kling-v2-6")
			return
		}
	case service.KlingEndpointImagesGeneration:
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
	if isResource || hasKlingElementRefs(body) {
		var err error
		elementRelay, err = h.gatewayService.SingleKlingElementRelay(ctx, apiKey.GroupID)
		if err != nil {
			h.errorResponse(c, http.StatusServiceUnavailable, "kling_element_relay_unavailable", "Element library requires one configured Kling relay in this group")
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
		usage, err = service.PrepareKlingUsage(ctx, endpoint, model, body)
		if err != nil {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", err.Error())
			return
		}
		if usage.ImageInputSize == "8K" && !h.gatewayService.Kling8KPriceConfigured(ctx, apiKey) {
			h.errorResponse(c, http.StatusBadRequest, "kling_8k_price_required", "Configure an 8K image price or a legacy 4K+ price before using Kling 8K")
			return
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
	selectionID := taskID
	if isResource {
		selectionID = ""
	}
	selection, err := h.selectKlingAccount(ctx, apiKey, subject.UserID, selectionID, model)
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
	result, forwardErr := h.gatewayService.ForwardKling(ctx, responseContext, account, endpoint, taskID, body)
	if forwardErr == nil && responseMode == "content" {
		forwardErr = h.gatewayService.ForwardKlingStudioContent(ctx, c, result)
	}
	if forwardErr != nil {
		if c.Writer.Written() {
			return
		}
		var klingErr *service.KlingUpstreamError
		if errors.As(forwardErr, &klingErr) {
			c.JSON(klingErr.StatusCode, gin.H{"error": gin.H{"type": "kling_upstream_error", "code": klingErr.Code, "message": klingErr.Message}})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"type": "upstream_error", "message": forwardErr.Error()}})
		return
	}
	if result == nil || isResource {
		return
	}
	if responseMode == "unified_image" && isCreation {
		h.bindKlingImage(c, apiKey, account, result, model, body, usage)
		return
	}
	if result.TaskID != "" && isCreation {
		_ = h.gatewayService.BindGrokMediaVideoRequestAccount(ctx, apiKey.GroupID, result.TaskID, subject.UserID, apiKey.ID, account.ID)
	}
	// Kling charges an accepted generation request once. The submit response only
	// contains a task id, so stamp the billable unit from the endpoint here.
	if isCreation {
		result.ImageCount = usage.ImageCount
		result.VideoCount = usage.VideoCount
		result.DurationSeconds = usage.VideoSeconds
		h.recordKlingUsage(c, apiKey, subject, account, model, taskID, result, usage)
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
		if gjson.GetBytes(body, "video").Exists() {
			h.errorResponse(c, http.StatusBadRequest, "unsupported_video_element", "Video element duration cannot be verified for billing")
			return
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
		row, err := h.klingBatchQueryItem(c.Request.Context(), key, subject.UserID, id)
		if err != nil {
			var upstream *service.KlingUpstreamError
			if errors.As(err, &upstream) {
				c.JSON(upstream.StatusCode, gin.H{"error": gin.H{"type": "kling_upstream_error", "code": upstream.Code, "message": upstream.Message}})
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

func (h *OpenAIGatewayHandler) klingBatchQueryItem(ctx context.Context, key *service.APIKey, userID int64, id string) (json.RawMessage, error) {
	selection, err := h.selectKlingAccount(ctx, key, userID, id, "")
	if err != nil || selection == nil || selection.Account == nil {
		return nil, service.ErrNoAvailableAccounts
	}
	if selection.ReleaseFunc != nil {
		defer selection.ReleaseFunc()
	}
	result, err := h.gatewayService.ForwardKling(klingCaller(ctx, key, userID), nil, selection.Account, service.KlingEndpointQueryKling4, id, nil)
	if err != nil {
		return nil, err
	}
	if result == nil || result.TaskID != id || !json.Valid(result.RawTask) {
		return nil, errors.New("unexpected upstream task result")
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
