package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const dreaminaStudioEndpoint = "/api/v1/video-studio/dreamina"
const dreaminaAPIEndpoint = "/dreamina/v1"

type dreaminaStudioTaskResponse struct {
	*service.DreaminaVideoTask
	PriceEstimate *float64 `json:"price_estimate,omitempty"`
}

func dreaminaStudioError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func writeDreaminaUpstreamError(c *gin.Context, err error) {
	var upstream *service.DreaminaUpstreamError
	if errors.As(err, &upstream) {
		if upstream.StatusCode >= 400 && upstream.StatusCode < 500 && upstream.StatusCode != 401 && upstream.StatusCode != 403 {
			if len(upstream.Body) > 0 {
				c.Data(upstream.StatusCode, "application/json", upstream.Body)
			} else {
				dreaminaStudioError(c, upstream.StatusCode, "DREAMINA_REJECTED", upstream.Message)
			}
			return
		}
		if upstream.StatusCode == http.StatusGatewayTimeout {
			dreaminaStudioError(c, 504, "DREAMINA_TIMEOUT", "Dreamina timed out. Check the original task before trying again.")
			return
		}
	}
	logger.FromContext(c.Request.Context()).Warn("Dreamina Studio upstream failed", zap.Error(err))
	dreaminaStudioError(c, 502, "DREAMINA_UNAVAILABLE", "Dreamina upstream is unavailable")
}

func (h *OpenAIGatewayHandler) dreaminaStudioAuth(c *gin.Context) (*service.APIKey, middleware.AuthSubject, bool) {
	key, validKey := middleware.GetAPIKeyFromContext(c)
	subject, authenticated := middleware.GetAuthSubjectFromContext(c)
	if !validKey || !authenticated || key == nil || key.User == nil {
		dreaminaStudioError(c, 401, "UNAUTHENTICATED", "User not authenticated")
		return nil, subject, false
	}
	if key.GroupID == nil || key.Group == nil || key.Group.Platform != service.PlatformKling || !service.GroupAllowsImageGeneration(key.Group) {
		dreaminaStudioError(c, 403, "DREAMINA_GROUP_REQUIRED", "Dreamina requires a Kling group with media generation enabled")
		return nil, subject, false
	}
	return key, subject, true
}

func (h *OpenAIGatewayHandler) DreaminaStudioAssets(c *gin.Context) {
	key, subject, ok := h.dreaminaStudioAuth(c)
	if !ok {
		return
	}
	mimeType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || service.DreaminaAssetMediaType(mimeType) == "" {
		dreaminaStudioError(c, 415, "DREAMINA_ASSET_TYPE", "Unsupported Dreamina reference format")
		return
	}
	size := c.Request.ContentLength
	if size < 1 || size > service.DreaminaMaxAssetBytes {
		dreaminaStudioError(c, 413, "DREAMINA_ASSET_SIZE", "Dreamina reference files must be between 1 byte and 32 MiB")
		return
	}
	// The relay meters uploads per caller, the same hash as the Kling relay.
	ctx := klingCaller(c.Request.Context(), key, subject.UserID)
	account, err := h.gatewayService.DreaminaRelayAccount(ctx, *key.GroupID)
	if err != nil {
		dreaminaStudioError(c, 503, "DREAMINA_NO_ACCOUNT", "No eligible Dreamina relay")
		return
	}
	asset, err := h.gatewayService.DreaminaUploadAsset(ctx, account, c.Request.Body, size, mimeType)
	if err != nil {
		writeDreaminaUpstreamError(c, err)
		return
	}
	binding := service.DreaminaStudioAssetBinding{AccountID: account.ID, MediaType: asset.MediaType, APIKeyID: key.ID}
	if err = h.gatewayService.StoreDreaminaStudioBinding(ctx, *key.GroupID, subject.UserID, "asset", asset.ID, binding); err != nil {
		response.ErrorFrom(c, service.ErrIdempotencyStoreUnavail)
		return
	}
	c.JSON(http.StatusOK, asset)
}

func (h *OpenAIGatewayHandler) DreaminaModels(c *gin.Context) {
	key, subject, ok := h.dreaminaStudioAuth(c)
	if !ok {
		return
	}
	kind := c.DefaultQuery("type", "video")
	if kind != "image" && kind != "video" {
		dreaminaStudioError(c, 400, "DREAMINA_MODEL_TYPE", "Model type must be image or video")
		return
	}
	ctx := klingCaller(c.Request.Context(), key, subject.UserID)
	account, err := h.gatewayService.DreaminaRelayAccount(ctx, *key.GroupID)
	if err != nil {
		dreaminaStudioError(c, 503, "DREAMINA_NO_ACCOUNT", "No eligible Dreamina relay")
		return
	}
	models, err := h.gatewayService.DreaminaModels(ctx, account, kind)
	if err != nil {
		writeDreaminaUpstreamError(c, err)
		return
	}
	allowed := make([]service.DreaminaModel, 0, len(models))
	for _, model := range models {
		if key.Group.ModelAllowlist.Allows(model.ID) {
			allowed = append(allowed, model)
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": allowed})
}

func (h *OpenAIGatewayHandler) DreaminaStudioQuotes(c *gin.Context) {
	h.DreaminaQuote(c, "videos")
}

func (h *OpenAIGatewayHandler) DreaminaQuote(c *gin.Context, media string) {
	key, subject, ok := h.dreaminaStudioAuth(c)
	if !ok {
		return
	}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			dreaminaStudioError(c, 413, "DREAMINA_REQUEST_SIZE", "Dreamina quote request is too large")
		} else {
			dreaminaStudioError(c, 400, "DREAMINA_PLAN_INVALID", "Unable to read the generation request")
		}
		return
	}
	var plan service.DreaminaVideoPlan
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&plan) != nil || !json.Valid(body) || strings.TrimSpace(plan.Model) == "" {
		dreaminaStudioError(c, 400, "DREAMINA_PLAN_INVALID", "Invalid Dreamina request")
		return
	}
	if !key.Group.ModelAllowlist.Allows(plan.Model) {
		dreaminaStudioError(c, 404, "MODEL_NOT_ALLOWED", "Dreamina model is not available in this group")
		return
	}
	if len(plan.References) > 70 || len(plan.Content) != 1 {
		dreaminaStudioError(c, 400, "DREAMINA_PLAN_INVALID", "Invalid Dreamina prompt or references")
		return
	}
	reqLog := requestLogger(
		c,
		"handler.openai_gateway.dreamina_studio",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", key.ID),
		zap.Any("group_id", key.GroupID),
		zap.String("model", plan.Model),
	)
	if decision := h.checkSecurityAudit(c, reqLog, key, subject, service.ContentModerationProtocolOpenAIImages, plan.Model, body); decision != nil && !decision.AllowNextStage {
		h.openAISecurityAuditError(c, decision)
		return
	}
	if relayAccount, relayErr := h.gatewayService.DreaminaRelayAccount(c.Request.Context(), *key.GroupID); relayErr == nil && relayAccount != nil {
		if rejectSelectedAccountIfModerated(c, relayAccount.ID, nil, h.openAISecurityAuditError) {
			return
		}
	}
	clientKey, err := service.NormalizeIdempotencyKey(c.GetHeader("Idempotency-Key"))
	if err != nil || clientKey == "" {
		dreaminaStudioError(c, 400, "DREAMINA_IDEMPOTENCY_REQUIRED", "A valid Idempotency-Key is required")
		return
	}
	coordinator := service.DefaultIdempotencyCoordinator()
	if coordinator == nil {
		response.ErrorFrom(c, service.ErrIdempotencyStoreUnavail)
		return
	}

	groupID := *key.GroupID
	scope := fmt.Sprintf("dreamina.quote.%d.%d", groupID, subject.UserID)
	kind := "video"
	route := dreaminaStudioEndpoint + "/quotes"
	if media == "images" {
		kind = "image"
		scope += ".image"
		route = dreaminaAPIEndpoint + "/images"
	}
	upstreamKey := "sub2api:" + service.HashIdempotencyKey(scope+":"+clientKey)
	opts := service.IdempotencyExecuteOptions{
		Scope: scope, Route: route, Method: http.MethodPost,
		IdempotencyKey: clientKey, Payload: plan, ExecutionTimeout: 195 * time.Second,
		TTL: 30 * 24 * time.Hour,
	}
	result, err := coordinator.Execute(klingCaller(c.Request.Context(), key, subject.UserID), opts, func(ctx context.Context) (any, error) {
		account, err := h.gatewayService.DreaminaRelayAccount(ctx, groupID)
		if err != nil {
			return nil, err
		}
		for _, ref := range plan.References {
			var binding service.DreaminaStudioAssetBinding
			owned, err := h.gatewayService.LoadDreaminaStudioBinding(ctx, groupID, subject.UserID, "asset", ref.ID, &binding)
			if err != nil {
				return nil, err
			}
			// The relay scopes assets by caller, which includes the API key.
			if !owned || binding.MediaType != ref.MediaType || binding.AccountID != account.ID || binding.APIKeyID != 0 && binding.APIKeyID != key.ID {
				return nil, &service.DreaminaUpstreamError{StatusCode: 400, Body: json.RawMessage(`{"error":{"message":"Reference is unavailable. Upload it again before requesting a quote."}}`)}
			}
		}
		models, err := h.gatewayService.DreaminaModels(ctx, account, kind)
		if err != nil {
			return nil, err
		}
		var model *service.DreaminaModel
		for i := range models {
			if models[i].ID == plan.Model {
				model = &models[i]
				break
			}
		}
		var validationError error
		if model == nil {
			validationError = errors.New("requested Dreamina model is unavailable on this relay")
		} else if media == "images" {
			validationError = model.ValidateImage(plan)
		} else {
			validationError = model.ValidateVideo(plan)
		}
		if validationError != nil {
			raw, _ := json.Marshal(gin.H{"error": gin.H{"message": validationError.Error()}})
			return nil, &service.DreaminaUpstreamError{StatusCode: 400, Body: raw}
		}
		// Bind the same relay for retries even if the caller disconnected.
		draft := service.DreaminaStudioDraft{APIKeyID: key.ID, Media: media, AccountID: account.ID, Key: upstreamKey, Plan: body, CreatedAt: time.Now()}
		pricingGroup := *key.Group
		pricingGroup.RateMultiplier = h.gatewayService.ResolveUserGroupRateMultiplier(ctx, subject.UserID, groupID, key.Group.RateMultiplier)
		draft.UnitPrice, draft.Total = service.DreaminaRetailQuote(plan, media, &pricingGroup)
		if draft.Total == nil || !service.MediaPriceConfigured(draft.UnitPrice) {
			return nil, &service.DreaminaUpstreamError{StatusCode: 409, Body: json.RawMessage(`{"error":{"code":"DREAMINA_PRICE_REQUIRED","message":"Configure a price for this model and resolution before quoting."}}`)}
		}
		task, err := h.gatewayService.DreaminaQuote(ctx, account, media, draft.Plan, draft.Key)
		if err != nil {
			return nil, err
		}
		if err = h.gatewayService.StoreDreaminaStudioBinding(ctx, groupID, subject.UserID, "task", task.ID, draft); err != nil {
			return nil, service.ErrIdempotencyStoreUnavail.WithCause(err)
		}
		return dreaminaStudioTaskResponse{task, draft.Total}, nil
	})
	if err != nil {
		var upstream *service.DreaminaUpstreamError
		if errors.As(err, &upstream) {
			writeDreaminaUpstreamError(c, err)
		} else if errors.Is(err, service.ErrNoAvailableAccounts) {
			dreaminaStudioError(c, 503, "DREAMINA_NO_ACCOUNT", "No eligible Dreamina relay")
		} else if errors.Is(err, service.ErrIdempotencyInProgress) || errors.Is(err, service.ErrIdempotencyRetryBackoff) ||
			errors.Is(err, service.ErrIdempotencyKeyConflict) || errors.Is(err, service.ErrIdempotencyStoreUnavail) {
			response.ErrorFrom(c, err)
		} else {
			writeDreaminaUpstreamError(c, err)
		}
		return
	}
	writeDreaminaTask(c, result.Data)
}

func (h *OpenAIGatewayHandler) dreaminaStudioLoad(c *gin.Context, key *service.APIKey, userID int64, media string) (*service.Account, *service.DreaminaStudioDraft, string) {
	id := c.Param("request_id")
	if c.GetBool(unifiedDreaminaKey) {
		id = strings.TrimPrefix(id, dreaminaTaskPrefix)
	}
	if !service.IsDreaminaTaskID(id) {
		dreaminaStudioError(c, 404, "DREAMINA_TASK_NOT_FOUND", "Dreamina task not found")
		return nil, nil, ""
	}
	ctx := c.Request.Context()
	var draft service.DreaminaStudioDraft
	found, err := h.gatewayService.LoadDreaminaStudioBinding(ctx, *key.GroupID, userID, "task", id, &draft)
	if err != nil {
		response.ErrorFrom(c, service.ErrIdempotencyStoreUnavail)
		return nil, nil, ""
	}
	if draft.Media == "" {
		draft.Media = "videos"
	}
	if !found || draft.Media != media || (draft.APIKeyID != 0 && draft.APIKeyID != key.ID) {
		dreaminaStudioError(c, 404, "DREAMINA_TASK_NOT_FOUND", "Dreamina task not found")
		return nil, nil, ""
	}
	account, err := h.gatewayService.DreaminaBoundRelay(ctx, *key.GroupID, draft.AccountID)
	if err != nil {
		dreaminaStudioError(c, 503, "DREAMINA_BOUND_ACCOUNT", "The original Dreamina relay is unavailable")
		return nil, nil, ""
	}
	setOpsSelectedAccount(c, account.ID, account.Platform)
	return account, &draft, id
}

func (h *OpenAIGatewayHandler) DreaminaStudioApprove(c *gin.Context) {
	h.DreaminaApprove(c, "videos")
}

func (h *OpenAIGatewayHandler) DreaminaApprove(c *gin.Context, media string) {
	key, subject, ok := h.dreaminaStudioAuth(c)
	if !ok {
		return
	}
	account, draft, id := h.dreaminaStudioLoad(c, key, subject.UserID, media)
	if draft == nil {
		return
	}
	var approval struct {
		Ceiling *int `json:"approved_credit_ceiling"`
	}
	if c.ShouldBindJSON(&approval) != nil || approval.Ceiling == nil || *approval.Ceiling < 0 || *approval.Ceiling > math.MaxInt32 {
		dreaminaStudioError(c, 400, "DREAMINA_APPROVAL_INVALID", "A valid approved credit ceiling is required")
		return
	}
	var plan service.DreaminaVideoPlan
	if json.Unmarshal(draft.Plan, &plan) != nil || !key.Group.ModelAllowlist.Allows(plan.Model) {
		dreaminaStudioError(c, 404, "MODEL_NOT_ALLOWED", "Dreamina model is not available in this group")
		return
	}
	if draft.Total == nil || draft.UnitPrice == nil {
		dreaminaStudioError(c, 409, "DREAMINA_PRICE_REQUIRED", "Configure the Dreamina model or group price for this resolution, then request a new quote.")
		return
	}
	ctx, cancel := context.WithTimeout(klingCaller(context.WithoutCancel(c.Request.Context()), key, subject.UserID), 195*time.Second)
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	subscription, _ := middleware.GetSubscriptionFromContext(c)
	if h.billingCacheService == nil {
		response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
		return
	}
	// Query first to make a repeated approval a read even after credits were used.
	task, err := h.gatewayService.DreaminaStatus(ctx, account, media, id)
	if err != nil {
		writeDreaminaUpstreamError(c, err)
		return
	}
	if task.Relay.Phase == "awaiting_approval" {
		if !account.IsSchedulable() {
			dreaminaStudioError(c, 503, "DREAMINA_BOUND_ACCOUNT", "The original Dreamina relay is paused")
			return
		}
		if task.Relay.MaxCredits == nil || *approval.Ceiling != *task.Relay.MaxCredits {
			dreaminaStudioError(c, 409, "DREAMINA_APPROVAL_INVALID", "Review the latest quote before approving the credit ceiling")
			return
		}
		if err = h.billingCacheService.CheckBillingEligibility(ctx, key.User, key, key.Group, subscription, service.PlatformKling); err != nil {
			writeDreaminaBillingError(c, err)
			return
		}
		reservation, err := h.billingCacheService.ReserveFixedCharge(ctx, key.User, key, key.Group, subscription, *draft.Total)
		if err != nil {
			writeDreaminaBillingError(c, err)
			return
		}
		if reservation != nil {
			defer reservation.HandlerDone()
		}
		task, err = h.gatewayService.DreaminaApprove(ctx, account, media, draft.Plan, draft.Key, id, *approval.Ceiling)
		if err != nil {
			writeDreaminaUpstreamError(c, err)
			return
		}
	}
	if !h.dreaminaStudioRecordSuccess(c, key, account, draft, task) {
		return
	}
	writeDreaminaTask(c, dreaminaStudioTaskResponse{task, draft.Total})
}

func writeDreaminaBillingError(c *gin.Context, err error) {
	status, code, message, retryAfter := billingErrorDetails(err)
	if retryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(retryAfter))
	}
	dreaminaStudioError(c, status, code, message)
}

func (h *OpenAIGatewayHandler) DreaminaStudioTask(c *gin.Context, content bool) {
	h.DreaminaTask(c, "videos", content)
}

func (h *OpenAIGatewayHandler) DreaminaTask(c *gin.Context, media string, content bool) {
	key, subject, ok := h.dreaminaStudioAuth(c)
	if !ok {
		return
	}
	account, draft, id := h.dreaminaStudioLoad(c, key, subject.UserID, media)
	if draft == nil {
		return
	}
	index, validIndex := dreaminaContentIndex(c)
	if content && !validIndex {
		dreaminaStudioError(c, 400, "DREAMINA_INDEX_INVALID", fmt.Sprintf("index must be an output number from 0 to %d", service.DreaminaMaxContentIndex))
		return
	}
	ctx := klingCaller(c.Request.Context(), key, subject.UserID)
	task, err := h.gatewayService.DreaminaStatus(ctx, account, media, id)
	if err != nil {
		writeDreaminaUpstreamError(c, err)
		return
	}
	if !h.dreaminaStudioRecordSuccess(c, key, account, draft, task) {
		return
	}
	if !content {
		writeDreaminaTask(c, dreaminaStudioTaskResponse{task, draft.Total})
		return
	}
	if task.Status != "succeeded" {
		code := "DREAMINA_VIDEO_NOT_READY"
		if media == "images" {
			code = "DREAMINA_IMAGE_NOT_READY"
		}
		dreaminaStudioError(c, 409, code, "Dreamina output is not ready")
		return
	}
	result, err := h.gatewayService.DreaminaContent(ctx, account, media, id, index, c.GetHeader("Range"))
	if err != nil {
		var upstream *service.DreaminaUpstreamError
		if errors.As(err, &upstream) && upstream.ContentRange != "" {
			c.Header("Content-Range", upstream.ContentRange)
		}
		writeDreaminaUpstreamError(c, err)
		return
	}
	defer func() { _ = result.Body.Close() }()
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	for _, name := range []string{"Accept-Ranges", "Content-Range"} {
		if value := result.Header.Get(name); value != "" {
			c.Header(name, value)
		}
	}
	// 200 or, for a single-range request, 206 with the range's Content-Length.
	c.DataFromReader(result.StatusCode, result.ContentLength, result.Header.Get("Content-Type"), result.Body, nil)
}

// dreaminaContentIndex reads ?index=N, the output to download; 0 when omitted.
func dreaminaContentIndex(c *gin.Context) (int, bool) {
	raw, present := c.GetQuery("index")
	if !present {
		return 0, true
	}
	index, err := strconv.Atoi(raw)
	if err != nil || index < 0 || index > service.DreaminaMaxContentIndex || strconv.Itoa(index) != raw {
		return 0, false
	}
	return index, true
}

func (h *OpenAIGatewayHandler) dreaminaStudioRecordSuccess(c *gin.Context, key *service.APIKey, account *service.Account, draft *service.DreaminaStudioDraft, task *service.DreaminaVideoTask) bool {
	if task.Status != "succeeded" {
		return true
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 12*time.Second)
	defer cancel()
	bindingID := service.DreaminaStudioUsagePrefix + task.ID
	if draft.Media == "images" {
		bindingID = "dreamina-image:" + task.ID
	}
	claimed, err := h.gatewayService.ClaimGrokVideoBilling(ctx, bindingID, key.User.ID, key.ID)
	if err == nil && !claimed {
		return true
	}
	var plan service.DreaminaVideoPlan
	if err == nil {
		err = json.Unmarshal(draft.Plan, &plan)
	}
	if err == nil && draft.Total != nil && draft.UnitPrice != nil {
		subscription, _ := middleware.GetSubscriptionFromContext(c)
		result := &service.OpenAIForwardResult{
			Model: plan.Model, BillingModel: plan.Model, UpstreamModel: plan.Model, RequestID: bindingID,
			ResponseID: task.ID, Duration: time.Since(draft.CreatedAt),
		}
		// The quote covers every requested output. Bill each delivered one, so
		// a partial result costs only its share.
		requested := plan.Outputs()
		delivered := requested
		if n := len(task.Relay.Resources); n > 0 && n < requested {
			delivered = n
		}
		cost := &service.CostBreakdown{ActualCost: *draft.Total * float64(delivered) / float64(requested)}
		if draft.Media == "images" {
			result.ImageCount = delivered
			result.ImageInputSize = service.DreaminaImageBillingTier(plan.Resolution)
			result.ImageSize = result.ImageInputSize
			cost.TotalCost, cost.BillingMode = *draft.UnitPrice*float64(delivered), string(service.BillingModeImage)
		} else {
			result.VideoCount = delivered
			result.VideoResolution = strings.ToLower(plan.Resolution)
			result.VideoDurationSeconds = plan.Duration
			cost.TotalCost, cost.BillingMode = *draft.UnitPrice*float64(plan.Duration)*float64(delivered), string(service.BillingModeVideo)
		}
		result.DreaminaQuoteCost = cost
		err = h.gatewayService.RecordMediaReceipt(ctx, &service.OpenAIRecordUsageInput{
			Result: result, APIKey: key, User: key.User, Account: account, Subscription: subscription,
			InboundEndpoint: c.FullPath(), UpstreamEndpoint: dreaminaAPIEndpoint + "/" + draft.Media,
			APIKeyService: h.apiKeyService, QuotaPlatform: service.PlatformKling,
			RequestPayloadHash: service.HashUsageRequestPayload(draft.Plan),
		})
	} else if err == nil {
		err = errors.New("approved Dreamina task has no pricing snapshot")
	}
	if err == nil {
		return true
	}
	if claimed {
		_ = h.gatewayService.ReleaseGrokVideoBilling(ctx, bindingID, key.User.ID, key.ID)
	}
	logger.FromContext(ctx).Warn("Unable to record Dreamina usage", zap.String("task_id", task.ID), zap.Error(err))
	dreaminaStudioError(c, 503, "DREAMINA_BILLING_UNAVAILABLE", "The output is ready. Retry the original task to finalize billing.")
	return false
}
