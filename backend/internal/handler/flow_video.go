package handler

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func flowAuth(c *gin.Context) (*service.APIKey, middleware.AuthSubject, bool) {
	k, ok := middleware.GetAPIKeyFromContext(c)
	subject, auth := middleware.GetAuthSubjectFromContext(c)
	if !ok || !auth || k == nil || k.User == nil || k.User.ID != subject.UserID || k.GroupID == nil || k.Group == nil || k.Group.Platform != service.PlatformFlow || !service.GroupAllowsImageGeneration(k.Group) {
		c.AbortWithStatusJSON(403, gin.H{"error": gin.H{"message": "A media-enabled Flow key is required"}})
		return nil, subject, false
	}
	return k, subject, true
}

func flowResponse(t service.FlowTask) gin.H {
	out := gin.H{"id": t.ID, "request_id": t.ID, "model": t.Model, "status": t.Status, "provider": "flow", "duration": t.Duration, "resolution": t.Resolution, "aspect_ratio": t.Ratio}
	switch t.Status {
	case "completed":
		path := "/v1/videos/" + t.ID + "/content"
		out["url"] = path
		out["video"] = gin.H{"url": path}
		out["can_extend"] = t.MediaID != ""
		out["progress"] = 100
	case "failed":
		out["error"] = gin.H{"message": "Flow generation or delivery failed"}
	}
	return out
}

func (h *OpenAIGatewayHandler) FlowLookup(c *gin.Context, content bool) {
	key, sub, ok := flowAuth(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	t, found, err := h.gatewayService.LoadFlowTask(ctx, *key.GroupID, sub.UserID, c.Param("request_id"))
	if err != nil {
		h.errorResponse(c, 503, "api_error", "Video storage unavailable")
		return
	}
	if !found || !key.Group.ModelAllowlist.Allows(t.Model) {
		h.errorResponse(c, 404, "not_found_error", "Video not found")
		return
	}
	if !content {
		c.JSON(200, flowResponse(t))
		return
	}
	if t.Status != "completed" || t.URL == "" {
		h.errorResponse(c, 409, "invalid_request_error", "Video not ready")
		return
	}
	resp, err := service.FlowDownload(ctx, t.URL, c.GetHeader("Range"))
	if err != nil {
		h.errorResponse(c, 502, "upstream_error", "Video expired or unavailable")
		return
	}
	defer func() { _ = resp.Body.Close() }()
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	for _, name := range []string{"Content-Range", "Accept-Ranges"} {
		if v := resp.Header.Get(name); v != "" {
			c.Header(name, v)
		}
	}
	c.DataFromReader(resp.StatusCode, resp.ContentLength, "video/mp4", io.LimitReader(resp.Body, 128<<20), nil)
}

func (h *OpenAIGatewayHandler) FlowCreate(c *gin.Context) {
	key, sub, ok := flowAuth(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	uid, gid := sub.UserID, *key.GroupID
	log := requestLogger(c, "handler.flow_video", zap.Int64("user_id", uid))
	if !h.ensureResponsesDependencies(c, log) {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 44<<20))
	if err != nil {
		h.errorResponse(c, 400, "invalid_request_error", "Invalid or oversized Flow request")
		return
	}
	p, err := service.ParseFlowPlan(raw)
	if err != nil {
		h.errorResponse(c, 400, "invalid_request_error", err.Error())
		return
	}
	t := &p.Task
	if !key.Group.ModelAllowlist.Allows(t.Model) || p.SourceID != "" && !key.Group.ModelAllowlist.Allows(t.Model+"-extend") {
		h.errorResponse(c, 403, "permission_error", "Flow model not allowed")
		return
	}
	idem := c.GetHeader("Idempotency-Key")
	if len(idem) > 200 {
		h.errorResponse(c, 400, "invalid_request_error", "Idempotency key too long")
		return
	}
	if idem == "" {
		idem = uuid.NewString()
	}
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%d:%s", uid, gid, key.ID, idem)))
	t.ID = fmt.Sprintf("flow_%x", digest[:16])
	t.Hash = service.HashUsageRequestPayload(raw)
	prior, found, err := h.gatewayService.LoadFlowTask(ctx, gid, uid, t.ID)
	if err != nil {
		h.errorResponse(c, 503, "api_error", "Video storage unavailable")
		return
	}
	if found {
		if prior.Hash != t.Hash {
			h.errorResponse(c, 409, "invalid_request_error", "Idempotency key already used")
			return
		}
		c.JSON(200, flowResponse(prior))
		return
	}
	var source service.FlowTask
	if p.SourceID != "" {
		source, found, err = h.gatewayService.LoadFlowTask(ctx, gid, uid, p.SourceID)
		if err != nil || !found || source.AccountID <= 0 || source.Model != t.Model || source.Status != "completed" || source.MediaID == "" || source.Ratio != t.Ratio || source.Resolution != t.Resolution {
			h.errorResponse(c, 400, "invalid_request_error", "Use an extendable video from the same group, model, resolution and aspect ratio")
			return
		}
	}
	group := *key.Group
	group.RateMultiplier = h.gatewayService.ResolveUserGroupRateMultiplier(ctx, uid, gid, group.RateMultiplier)
	unit := service.LookupVideoModelPrice(group.VideoModelPrices, t.Model, t.Resolution)
	price, priced := service.FlowPrices(t.Model, &group)[t.Resolution]
	if unit == nil || !priced {
		h.errorResponse(c, 409, "invalid_request_error", "Flow model price required for this resolution")
		return
	}
	cost := &service.CostBreakdown{TotalCost: *unit * float64(t.Duration), ActualCost: price * float64(t.Duration), BillingMode: string(service.BillingModeVideo)}
	subscription, _ := middleware.GetSubscriptionFromContext(c)
	if err = h.billingCacheService.CheckBillingEligibility(ctx, key.User, key, key.Group, subscription, service.PlatformFlow); err != nil {
		writeDreaminaBillingError(c, err)
		return
	}
	setOpsRequestContext(c, t.Model, false)
	info := service.ParseGrokMediaRequest("application/json", raw)
	info.InputImageURLs = p.Images
	if decision := h.checkSecurityAudit(c, log, key, sub, service.ContentModerationProtocolOpenAIImages, t.Model, info.ModerationBody()); decision != nil && !decision.AllowNextStage {
		h.openAISecurityAuditError(c, decision)
		return
	}

	// Admission slots and the price reservation belong to the worker after
	// submission. Do not release them on the HTTP request's cancellation.
	var releases []func()
	release := func() {
		for i := len(releases) - 1; i >= 0; i-- {
			if releases[i] != nil {
				releases[i]()
			}
		}
	}
	started := false
	defer func() {
		if !started {
			release()
		}
	}()
	undo, ok := h.acquireImageGenerationSlot(c, false)
	if !ok {
		return
	}
	releases = append(releases, undo)
	undo, ok, err = h.concurrencyHelper.TryAcquireUserSlot(ctx, uid, sub.Concurrency)
	if err != nil || !ok {
		h.errorResponse(c, 429, "rate_limit_error", "User concurrency exceeded")
		return
	}
	releases = append(releases, undo)
	accounts, err := h.gatewayService.FlowAccounts(ctx, gid, t.Model, p.SourceID != "", source.AccountID)
	if err != nil || len(accounts) == 0 {
		h.errorResponse(c, 503, "api_error", "No eligible Flow account")
		return
	}
	var a *service.Account
	for i := range accounts {
		undo, ok, err = h.concurrencyHelper.TryAcquireAccountSlot(ctx, accounts[i].ID, accounts[i].Concurrency)
		if err == nil && ok {
			a = &accounts[i]
			releases = append(releases, undo)
			break
		}
	}
	if a == nil {
		h.errorResponse(c, 429, "rate_limit_error", "Flow concurrency exceeded")
		return
	}
	if rejectSelectedAccountIfModerated(c, a.ID, nil, h.openAISecurityAuditError) {
		return
	}
	setOpsSelectedAccount(c, a.ID, a.Platform)
	service.SetOpsUpstreamModel(c, p.UpstreamModel)
	reservation, err := h.billingCacheService.ReserveFixedCharge(ctx, key.User, key, key.Group, subscription, cost.ActualCost)
	if err != nil {
		writeDreaminaBillingError(c, err)
		return
	}
	if reservation != nil {
		releases = append(releases, reservation.HandlerDone)
	}
	t.Status = "processing"
	t.CreatedAt = time.Now()
	t.AccountID = a.ID
	claimed, err := h.gatewayService.ClaimFlowTask(ctx, gid, uid, t.ID)
	if err != nil {
		h.errorResponse(c, 503, "api_error", "Video storage unavailable")
		return
	}
	if !claimed {
		h.errorResponse(c, 409, "invalid_request_error", "Submission already in progress")
		return
	}
	if err = h.gatewayService.SaveFlowTask(ctx, gid, uid, *t); err != nil {
		h.errorResponse(c, 503, "api_error", "Video storage unavailable")
		return
	}
	usage := &service.OpenAIRecordUsageInput{APIKey: key, User: key.User, Account: a, Subscription: subscription, InboundEndpoint: c.FullPath(), UpstreamEndpoint: "/v1/chat/completions", APIKeyService: h.apiKeyService, QuotaPlatform: service.PlatformFlow, RequestPayloadHash: t.Hash}
	started = true
	go func() {
		defer release()
		h.runFlow(p, source.MediaID, usage, cost)
	}()
	c.JSON(http.StatusOK, flowResponse(*t))
}

func (h *OpenAIGatewayHandler) runFlow(p service.FlowPlan, media string, usage *service.OpenAIRecordUsageInput, cost *service.CostBreakdown) {
	t := p.Task
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	log := logger.FromContext(ctx).With(zap.String("flow_task", t.ID))
	t.Status = "failed"
	defer func() {
		if recover() != nil {
			log.Error("Flow worker panic")
		}
		persist, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		for i := 0; i < 3; i++ {
			if h.gatewayService.SaveFlowTask(persist, *usage.APIKey.GroupID, usage.User.ID, t) == nil {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		log.Error("Unable to persist Flow result")
	}()
	url, id, err := h.gatewayService.GenerateFlow(ctx, usage.Account, p, media)
	if err != nil {
		log.Warn("Flow submission failed", zap.Error(err))
		return
	}
	usage.Result = &service.OpenAIForwardResult{Model: t.Model, BillingModel: t.Model, UpstreamModel: p.UpstreamModel, RequestID: t.ID, ResponseID: t.ID, Duration: time.Since(t.CreatedAt), VideoCount: 1, VideoResolution: t.Resolution, VideoDurationSeconds: t.Duration, DreaminaQuoteCost: cost}
	if err = h.gatewayService.RecordUsage(ctx, usage); err != nil {
		log.Warn("Flow settlement failed", zap.Error(err))
		return
	}
	t.Status = "completed"
	t.URL = url
	t.MediaID = id
}
