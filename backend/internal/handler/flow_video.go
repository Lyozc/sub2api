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
	case "settling":
		out["status"] = "processing"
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

// Capability checks must also apply to idempotent replays of completed
// submissions, not just GET status responses.
func (h *OpenAIGatewayHandler) authorizedFlowResponse(c *gin.Context, key *service.APIKey, t service.FlowTask) gin.H {
	response := flowResponse(t)
	if t.Status != "completed" || t.MediaID == "" {
		return response
	}
	response["can_extend"] = false
	if key == nil || key.Group == nil || key.GroupID == nil || !key.Group.ModelAllowlist.Allows(t.Model+"-extend") {
		return response
	}
	if value, ok := c.Get(mediaEntryPolicyKey); ok {
		policy, ok := value.(service.GroupModelAllowlist)
		if !ok || !policy.Allows(t.Model+"-extend") {
			return response
		}
	}
	if _, priced := service.FlowPrices(t.Model, key.Group)[t.Resolution]; !priced {
		return response
	}
	accounts, err := h.gatewayService.FlowAccounts(c.Request.Context(), *key.GroupID, t.Model, true, t.AccountID)
	response["can_extend"] = err == nil && len(accounts) > 0
	return response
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
	if !found || !t.AccessibleBy(key) || !key.Group.ModelAllowlist.Allows(t.Model) {
		h.errorResponse(c, 404, "not_found_error", "Video not found")
		return
	}
	if t.Status == "settling" {
		t, err = h.gatewayService.RecoverFlowTask(ctx, t, key, h.apiKeyService)
		if err != nil {
			c.Header("Retry-After", "5")
			h.errorResponse(c, 503, "api_error", "Video settlement pending. Retry this task.")
			return
		}
	}
	if !content {
		c.JSON(200, h.authorizedFlowResponse(c, key, t))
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
	c.DataFromReader(resp.StatusCode, resp.ContentLength, "video/mp4", resp.Body, nil)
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
		c.JSON(200, h.authorizedFlowResponse(c, key, prior))
		return
	}
	var source service.FlowTask
	if p.SourceID != "" {
		source, found, err = h.gatewayService.LoadFlowTask(ctx, gid, uid, p.SourceID)
		if err != nil || !found || !source.AccessibleBy(key) || source.AccountID <= 0 || source.Model != t.Model || source.Status != "completed" || source.MediaID == "" || source.Ratio != t.Ratio || source.Resolution != t.Resolution {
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
	t.UserID, t.GroupID, t.APIKeyID = uid, gid, key.ID
	t.UpstreamModel, t.InboundEndpoint = p.UpstreamModel, c.FullPath()
	t.TotalCost, t.ActualCost = cost.TotalCost, cost.ActualCost
	if subscription != nil && key.Group.IsSubscriptionType() {
		t.SubscriptionID = subscription.ID
	}
	claimed, err := h.gatewayService.BeginFlowTask(ctx, *t)
	if err != nil {
		h.errorResponse(c, 503, "api_error", "Video storage unavailable")
		return
	}
	if !claimed {
		h.errorResponse(c, 409, "invalid_request_error", "Submission already in progress")
		return
	}
	usage := &service.OpenAIRecordUsageInput{APIKey: key, User: key.User, Account: a, Subscription: subscription, APIKeyService: h.apiKeyService}
	started = true
	go func() {
		defer release()
		h.runFlow(p, source.MediaID, usage)
	}()
	c.JSON(http.StatusOK, flowResponse(*t))
}

func (h *OpenAIGatewayHandler) runFlow(p service.FlowPlan, media string, usage *service.OpenAIRecordUsageInput) {
	t := p.Task
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	log := logger.FromContext(ctx).With(zap.String("flow_task", t.ID))
	defer func() {
		if recover() != nil {
			log.Error("Flow worker panic")
			// Never overwrite a durable receipt after a possible debit.
			if t.Status == "processing" {
				t.Status = "failed"
				_ = h.persistFlowTask(t)
			}
		}
	}()
	url, id, err := h.gatewayService.GenerateFlow(ctx, usage.Account, p, media)
	if err != nil {
		t.Status = "failed"
		log.Warn("Flow submission failed", zap.Error(err))
		if err = h.persistFlowTask(t); err != nil {
			log.Error("Unable to persist failed Flow task", zap.Error(err))
		}
		return
	}
	t.Status, t.GeneratedAt, t.URL, t.MediaID = "settling", time.Now(), url, id
	if err = h.persistFlowTask(t); err != nil {
		log.Error("Unable to persist Flow result before settlement", zap.Error(err))
		return
	}
	// Only settlement can be retried, never GenerateFlow. A later authenticated
	// lookup can finish this exact receipt across a worker or database restart.
	for i := 0; i < 3; i++ {
		attempt, done := context.WithTimeout(context.Background(), 20*time.Second)
		_, err = h.gatewayService.SettleFlowTask(attempt, t, usage)
		done()
		if err == nil {
			return
		}
		if i < 2 {
			time.Sleep(time.Duration(i+1) * time.Second)
		}
	}
	log.Warn("Flow receipt awaiting settlement retry", zap.Error(err))
}

func (h *OpenAIGatewayHandler) persistFlowTask(t service.FlowTask) error {
	var err error
	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = h.gatewayService.SaveFlowTask(ctx, t)
		cancel()
		if err == nil {
			return nil
		}
		if i < 2 {
			time.Sleep(time.Duration(i+1) * time.Second)
		}
	}
	return err
}
