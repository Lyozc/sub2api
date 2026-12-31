package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKlingBillingModelAddsProOnlyForDeclaredFamilies(t *testing.T) {
	pro := []byte(`{"mode":"pro"}`)
	for _, alias := range []string{"kling-v4-5-preview", "kling-v4-5", "kling-4.5", "kling-v4.5", "kling-video-v4_5_preview"} {
		require.True(t, IsKling45Model(alias), alias)
		require.Equal(t, KlingModel45, KlingBillingModel(alias, pro), alias)
		require.Equal(t, "kling-v4-5-preview", CanonicalVideoPriceFamily(alias), alias)
		_, err := PrepareKlingUsage(context.Background(), KlingEndpointText2Video, alias, []byte(`{"prompt":"rain","mode":"pro"}`))
		require.ErrorContains(t, err, "no std/pro mode", alias)
	}
	usage, err := PrepareKlingUsage(context.Background(), KlingEndpointText2Video, "kling-v4-5", []byte(`{"prompt":"rain","mode":"std"}`))
	require.NoError(t, err)
	require.Equal(t, KlingModel45, usage.BillingModel)
	require.Equal(t, VideoBillingResolution480P, usage.VideoResolution)

	// No catalog model declares a pro mode, so pro needs a configured price.
	require.Equal(t, "kling-v4", KlingBillingModel("kling-v4", pro))
	s := &OpenAIGatewayService{resolver: NewModelPricingResolver(nil, NewBillingService(&config.Config{}, nil))}
	key := &APIKey{Group: &Group{ID: 24}}
	require.Equal(t, "kling-v4", s.KlingVideoBillingModel(context.Background(), key, "kling-v4", pro))
	key.Group.VideoModelPrices = map[string]map[string]float64{"kling-v4-pro": {"720p": 0.3}, "kling-v4-5-preview-pro": {"480p": 9}}
	require.Equal(t, "kling-v4-pro", s.KlingVideoBillingModel(context.Background(), key, "kling-v4", pro))
	require.Equal(t, "kling-v4", s.KlingVideoBillingModel(context.Background(), key, "kling-v4", []byte(`{"mode":"std"}`)))
	require.Equal(t, KlingModel45, s.KlingVideoBillingModel(context.Background(), key, "kling-v4-5-preview", pro), "4.5 never bills a pro family")

	key.Group.VideoModelPrices = nil
	price := 0.4
	key.Group.ModelPricing = []ChannelModelPricing{{Models: []string{"kling-v3-pro"}, BillingMode: BillingModeVideo, Intervals: []PricingInterval{{TierLabel: "720p", PerRequestPrice: &price}}}}
	require.Equal(t, "kling-v3-pro", s.KlingVideoBillingModel(context.Background(), key, "kling-v3", pro), "a group pricing rule declares the pro family")
}

func TestKlingVideoPriceConfiguredRequiresAnAdministratorPrice(t *testing.T) {
	ctx := context.Background()
	s := &OpenAIGatewayService{resolver: NewModelPricingResolver(nil, NewBillingService(&config.Config{}, nil))}
	require.False(t, s.KlingVideoPriceConfigured(ctx, &APIKey{}, KlingModel45, "480p"))
	key := &APIKey{Group: &Group{ID: 24}}
	require.False(t, s.KlingVideoPriceConfigured(ctx, key, KlingModel45, ""))

	flat := 0.1
	key.Group.VideoPrice480P = &flat
	require.True(t, s.KlingVideoPriceConfigured(ctx, key, KlingModel45, ""), "an omitted resolution bills at 480p")
	require.False(t, s.KlingVideoPriceConfigured(ctx, key, KlingModel45, "1080p"))
	key.Group.VideoModelPrices = map[string]map[string]float64{"kling-v4-5": {"1080p": 0.3}}
	require.True(t, s.KlingVideoPriceConfigured(ctx, key, KlingModel45, "1080p"), "an alias key prices the 4.5 family")

	// Billing has no flat 4k price: with only the flat 480p price it charges
	// the default rate, so 4k needs a model price.
	require.InDelta(t, 0.201, (&BillingService{}).CalculateVideoCost("kling-v3", "4k", 1, 1, &VideoPriceConfig{Price480P: &flat}, 1).ActualCost, 1e-9)
	require.False(t, s.KlingVideoPriceConfigured(ctx, key, "kling-v3", "4k"))
	key.Group.VideoModelPrices["kling-v3"] = map[string]float64{"4k": 0.5}
	require.True(t, s.KlingVideoPriceConfigured(ctx, key, "kling-v3", "4k"))

	rule := &APIKey{Group: &Group{ID: 25}}
	tier := 0.2
	rule.Group.ModelPricing = []ChannelModelPricing{{Models: []string{"kling-v3"}, BillingMode: BillingModeVideo, Intervals: []PricingInterval{{TierLabel: "720p", PerRequestPrice: &tier}}}}
	require.True(t, s.KlingVideoPriceConfigured(ctx, rule, "kling-v3", "720p"))
	require.False(t, s.KlingVideoPriceConfigured(ctx, rule, "kling-v3", "1080p"))
	rule.Group.ModelPricing[0].PerRequestPrice = &tier
	require.True(t, s.KlingVideoPriceConfigured(ctx, rule, "kling-v3", "1080p"), "a rule's default price covers every tier")
	rule.Group.ModelPricing[0].BillingMode = BillingModeToken
	require.False(t, s.KlingVideoPriceConfigured(ctx, rule, "kling-v3", "720p"), "video billing ignores token rules")

	// A group video rule bills before the group's flat prices, so a tier the
	// rule leaves unpriced is refused even though a flat price exists.
	ruled := &APIKey{Group: &Group{ID: 26, VideoPrice1080P: &flat}}
	ruled.Group.ModelPricing = []ChannelModelPricing{{Models: []string{KlingModel45}, BillingMode: BillingModeVideo, Intervals: []PricingInterval{{TierLabel: "480p", PerRequestPrice: &tier}}}}
	require.True(t, s.KlingVideoPriceConfigured(ctx, ruled, KlingModel45, "480p"))
	require.False(t, s.KlingVideoPriceConfigured(ctx, ruled, KlingModel45, "1080p"))

	// Simple mode records usage without billing it, so it refuses nothing,
	// unless the key's rate limits count the cost.
	simple := &OpenAIGatewayService{cfg: &config.Config{RunMode: config.RunModeSimple}}
	require.True(t, simple.KlingVideoPriceConfigured(ctx, &APIKey{}, KlingModel45, "1080p"))
	simple.cfg.SimpleModeKeyRateLimitEnabled = true
	require.False(t, simple.KlingVideoPriceConfigured(ctx, &APIKey{RateLimit1d: 5}, KlingModel45, "1080p"))

	var none *OpenAIGatewayService
	require.True(t, none.KlingVideoPriceConfigured(ctx, key, KlingModel45, "480p"))
}

func TestKling45UsageDefaultsCountsAndDrafts(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		endpoint                 KlingEndpoint
		model, body              string
		seconds, count           int
		resolution, billingModel string
	}{
		{KlingEndpointKling45Text, KlingModel45, `{"prompt":"rain"}`, 5, 1, "480p", KlingModel45},
		{KlingEndpointKling45Image, KlingModel45, `{"contents":[{"type":"first_frame","url":"https://x/a.png"}],"settings":{"duration":45,"resolution":"1080p","n":4}}`, 45, 4, "1080p", KlingModel45},
		{KlingEndpointText2Video, "kling-v4.5", `{"prompt":"rain","duration":"3","video_count":2}`, 3, 2, "480p", KlingModel45},
		{KlingEndpointImage2Video, KlingModel45, `{"image":"https://x/a.png","duration":"45","resolution":"1080p","video_count":4}`, 45, 4, "1080p", KlingModel45},
		{KlingEndpointDraftToVideo, KlingModel45, `{"draft_id":"task-a-1"}`, 0, 1, "1080p", KlingModel45},
		{KlingEndpointKling45Draft, KlingModel45, `{"draft_id":"task-a-0","settings":{"resolution":"1080p"}}`, 0, 1, "1080p", KlingModel45},
	} {
		usage, err := PrepareKlingUsage(ctx, tc.endpoint, tc.model, []byte(tc.body))
		require.NoError(t, err, tc.body)
		require.Equal(t, []any{tc.seconds, tc.count, tc.resolution, tc.billingModel}, []any{usage.VideoSeconds, usage.VideoCount, usage.VideoResolution, usage.BillingModel}, tc.body)
	}
	for _, body := range []string{`{}`, `{"draft_id":7}`, `{"draft_id":"task"}`, `{"draft_id":"task-123"}`, `{"draft_id":"task -0"}`} {
		_, err := PrepareKlingUsage(ctx, KlingEndpointDraftToVideo, KlingModel45, []byte(body))
		require.Error(t, err, body)
	}
	draftID, source, err := KlingDraftSourceTaskID([]byte(`{"draft_id":"sub-1-a-12"}`))
	require.NoError(t, err)
	require.Equal(t, []string{"sub-1-a-12", "sub-1-a"}, []string{draftID, source})

	legacy := []byte(`{"task_id":"t","task_result":{"videos":[{"id":"t-0","duration":"12"},{"id":"t-1","duration":7.2}]}}`)
	native := []byte(`{"id":"t","outputs":[{"id":"t-0","duration":"9"}]}`)
	for _, tc := range []struct {
		task    []byte
		id      string
		seconds int
		found   bool
	}{
		{legacy, "t-0", 12, true}, {legacy, "t-1", 8, true}, {legacy, "t-2", 0, false},
		{native, "t-0", 9, true}, {[]byte(`{"task_result":{"videos":[{"id":"t-0","duration":""}]}}`), "t-0", 0, false},
	} {
		seconds, found := KlingDraftDurationSeconds(tc.task, tc.id)
		require.Equal(t, []any{tc.seconds, tc.found}, []any{seconds, found}, tc.id)
	}

	// Each output is billed: four 45 s 1080p outputs at 0.3 per second.
	prices := &VideoPriceConfig{ModelPrices: NormalizeVideoModelPrices(map[string]map[string]float64{KlingModel45: {"480p": 0.1, "1080p": 0.3}})}
	cost := (&BillingService{}).CalculateVideoCost(KlingModel45, "1080p", 4, 45, prices, 1)
	require.InDelta(t, 54, cost.ActualCost, 1e-9)
}

func TestForwardKlingErrorKeepsOnlySubmissionHeadersAndReceipt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		state, taskID string
		status        int
	}{
		{"accepted", "task-a", http.StatusServiceUnavailable},
		{"submission_unknown", "task-u", http.StatusBadGateway},
		{"rejected", "", http.StatusTooManyRequests},
	} {
		t.Run(tc.state, func(t *testing.T) {
			body := `{"code":5001,"message":"Kling accepted the task but local persistence failed. Keep the returned task_id; do not resubmit.","request_id":"req-1","data":{"submission_id":"sub-1","task_id":"task-x","submission_state":"` + tc.state + `"}}`
			if tc.taskID != "" {
				body = `{"code":5001,"message":"outcome","request_id":"req-1","data":{"submission_id":"sub-1","task_id":"` + tc.taskID + `","submission_state":"` + tc.state + `"}}`
			}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				w.Header().Set("Retry-After", "2")
				w.Header().Set("X-Kling-Submission-Id", "sub-1")
				w.Header().Set("X-Idempotency-Replayed", "true")
				w.Header().Set("X-Upstream-Debug", "internal")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, body)
			}))
			defer upstream.Close()
			account := &Account{Platform: PlatformKling, Credentials: map[string]any{"api_key": "ak|sk", "base_url": upstream.URL}}
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/kling/v1/videos/text2video", nil)
			_, err := (&OpenAIGatewayService{}).ForwardKling(context.Background(), c, account, KlingEndpointText2Video, "", []byte(`{"prompt":"x"}`))
			var upstreamErr *KlingUpstreamError
			require.True(t, errors.As(err, &upstreamErr))
			require.Equal(t, http.StatusBadGateway, upstreamErr.StatusCode)
			require.Equal(t, tc.taskID, upstreamErr.SubmissionTaskID())
			require.Equal(t, map[string]string{"submission_id": "sub-1", "task_id": firstNonEmpty(tc.taskID, "task-x"), "submission_state": tc.state}, upstreamErr.SubmissionReceipt())
			header := c.Writer.Header()
			require.Equal(t, []string{"2", "sub-1", "true"}, []string{header.Get("Retry-After"), header.Get("X-Kling-Submission-Id"), header.Get("X-Idempotency-Replayed")})
			require.Empty(t, header.Get("Content-Length"), "the handler writes a shorter body")
			require.Empty(t, header.Get("X-Upstream-Debug"))
			require.False(t, c.Writer.Written())
		})
	}
	require.Nil(t, (&KlingUpstreamError{Body: []byte(`{"code":1201,"data":{}}`)}).SubmissionReceipt())
	require.Equal(t, http.StatusForbidden, KlingErrorHTTPStatus(1103))
}

func TestKlingSuccessHeadersDropLengthAndHopByHopHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	copyKlingSuccessHeaders(c, http.Header{
		"Content-Length": {"308"}, "Connection": {"keep-alive, X-Hop"}, "Keep-Alive": {"timeout=5"},
		"Transfer-Encoding": {"chunked"}, "Te": {"trailers"}, "Trailer": {"X-Sum"}, "Upgrade": {"h2c"},
		"Proxy-Authenticate": {"Basic"}, "X-Hop": {"1"}, "X-Kling-Submission-Id": {"sub-1"}, "X-Custom": {"kept"},
	})
	header := c.Writer.Header()
	require.Equal(t, "sub-1", header.Get("X-Kling-Submission-Id"))
	require.Equal(t, "kept", header.Get("X-Custom"))
	for _, name := range []string{"Content-Length", "Connection", "Keep-Alive", "Transfer-Encoding", "Te", "Trailer", "Upgrade", "Proxy-Authenticate", "X-Hop"} {
		require.Empty(t, header.Get(name), name)
	}
}

func TestKlingSubmissionContextOutlivesTheClient(t *testing.T) {
	parent, cancel := context.WithCancel(WithKlingCaller(context.Background(), "caller"))
	defer cancel()
	for _, tc := range []struct {
		service *OpenAIGatewayService
		atLeast time.Duration
	}{
		{nil, 300 * time.Second},
		{&OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{ResponseHeaderTimeout: 600}}}, 600 * time.Second},
		{&OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{ResponseHeaderTimeout: 30}}}, 300 * time.Second},
	} {
		ctx, stop := tc.service.KlingSubmissionContext(parent)
		cancel()
		require.NoError(t, ctx.Err(), "a client disconnect must not cancel the submission")
		require.Equal(t, "caller", ctx.Value(klingCallerContext{}))
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.Greater(t, time.Until(deadline), tc.atLeast)
		stop()
		require.Error(t, ctx.Err())
	}
}
