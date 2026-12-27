//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestMediaFlowExtensionRequiresPricePermissionAndOriginalAccount(t *testing.T) {
	const model = "veo-3.1-fast"
	mapping := map[string]any{model: model}
	repo := openAIImagesFailoverAccountRepo{accounts: []service.Account{{ID: 54, Platform: service.PlatformFlow, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, GroupIDs: []int64{24}, Credentials: map[string]any{"base_url": "https://example.invalid", "api_key": "test-only", "model_mapping": mapping}}}}
	gateway := service.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, nil, &config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h := &OpenAIGatewayHandler{gatewayService: gateway}
	c, _ := grokMediaSlotContext(context.Background(), false)
	key, _ := middleware.GetAPIKeyFromContext(c)
	key.Group.Platform = service.PlatformFlow
	key.Group.VideoModelPrices = map[string]map[string]float64{model: {"720p": 10}}
	task := service.FlowTask{ID: "flow_example", Status: "completed", AccountID: 54, Model: model, Resolution: "720p", MediaID: "private-id"}
	canExtend := func() any { return h.authorizedFlowResponse(c, key, task)["can_extend"] }
	require.Equal(t, false, canExtend(), "base model alone does not allow extension")
	mapping[model+"-extend"] = model + "-extend"
	require.Equal(t, true, canExtend())
	task.AccountID = 55
	require.Equal(t, false, canExtend())
	task.AccountID = 54
	task.Resolution = "1080p"
	require.Equal(t, false, canExtend())
	task.Resolution = "720p"
	c.Set(mediaEntryPolicyKey, service.GroupModelAllowlist{Enabled: true, Models: []string{model}})
	require.Equal(t, false, canExtend())
	c.Set(mediaEntryPolicyKey, service.GroupModelAllowlist{})
	key.Group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{model}}
	require.Equal(t, false, canExtend())
}

type mediaKlingRepo struct{ grokMediaSlotRepo }

func (r mediaKlingRepo) ListByGroup(_ context.Context, gid int64) ([]service.Account, error) {
	if gid != 24 {
		return nil, nil
	}
	return r.accounts, nil
}

type mediaDebitRecorder struct {
	service.UsageBillingRepository
	events map[string]service.UsageBillingCommand
}

func (r *mediaDebitRecorder) Apply(_ context.Context, cmd *service.UsageBillingCommand) (*service.UsageBillingApplyResult, error) {
	previous, exists := r.events[cmd.RequestID]
	if exists && previous.RequestFingerprint != cmd.RequestFingerprint {
		return nil, service.ErrUsageBillingRequestConflict
	}
	r.events[cmd.RequestID] = *cmd
	return &service.UsageBillingApplyResult{Applied: !exists}, nil
}

func TestUnifiedImageKlingBillsConfirmedOutputWithOriginalPriceOnlyOnce(t *testing.T) {
	const model = "kling-image-v4_0"
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Default.RateMultiplier = 1
	repo := mediaKlingRepo{grokMediaSlotRepo{openAIImagesFailoverAccountRepo: openAIImagesFailoverAccountRepo{accounts: []service.Account{{
		ID: 1, Platform: service.PlatformKling, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 10, GroupIDs: []int64{24}, Credentials: map[string]any{"api_key": "test|only", "base_url": "https://kling.example.invalid", "model_mapping": map[string]any{model: model}},
	}}}}}
	slots := service.NewConcurrencyService(&grokMediaSlotsCache{accounts: map[string]int64{}, users: map[string]int64{}})
	usage := &klingStudioUsageRepo{}
	billing := &mediaDebitRecorder{events: map[string]service.UsageBillingCommand{}}
	submissions := 0
	phase := "submitted"
	transport := &grokMediaSlotUpstream{call: func(req *http.Request, _ int64) (*http.Response, error) {
		response := `{"code":0,"data":{"task_id":"job1","task_status":"` + phase + `"}}`
		if req.Method == "POST" {
			submissions++
			raw, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.Equal(t, "/v1/images/generations", req.URL.Path)
			require.Equal(t, model, gjson.GetBytes(raw, "model_name").String())
			require.Equal(t, "2k", gjson.GetBytes(raw, "resolution").String())
		} else {
			require.Equal(t, "/v1/images/generations/job1", req.URL.Path)
			if phase == "succeed" {
				response = `{"code":0,"data":{"task_id":"job1","task_status":"succeed","task_result":{"images":[{"url":"https://example.invalid/image"}]}}}`
			}
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}, nil
	}}
	svc := service.NewOpenAIGatewayService(repo, usage, billing, nil, nil, nil, &grokMediaSlotBindings{}, cfg, nil, slots, service.NewBillingService(cfg, nil), nil, &service.BillingCacheService{}, transport, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
	h := NewOpenAIGatewayHandler(svc, slots, nil, nil, nil, nil, nil, nil, cfg)
	rate := 1.0
	newContext := func() (*gin.Context, *httptest.ResponseRecorder) {
		c, w := grokMediaSlotContext(context.Background(), false)
		key, _ := middleware.GetAPIKeyFromContext(c)
		key.Group.Platform = service.PlatformKling
		key.Group.RateMultiplier = 1
		key.Group.ImagePrice2K = &rate
		c.Set("sub2api.media_resolved", true)
		c.Set(mediaModelKey, mediaModel{ID: model, Provider: "kling", ImageCapabilities: service.KlingImageCapabilities(model), UnitPrices: map[string]float64{"2k": 0.5}})
		c.Params = gin.Params{{Key: "request_id", Value: "kling-image:job1"}}
		return c, w
	}
	c, w := newContext()
	c.Request = httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(`{"model":"kling-image-v4_0","prompt":"red apple","n":1}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.UnifiedKlingImage(c)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Equal(t, "kling-image:job1", gjson.Get(w.Body.String(), "id").Str)
	require.Empty(t, billing.events)
	rate = 99
	for _, status := range []string{"processing", "succeed", "succeed"} {
		phase = status
		c, w = newContext()
		h.UnifiedImageLookup(c, false)
		require.Equal(t, 200, w.Code, w.Body.String())
		require.NotContains(t, w.Body.String(), "example.invalid")
		if status == "processing" {
			require.Empty(t, billing.events)
		}
	}
	require.Equal(t, 1, submissions)
	require.Len(t, billing.events, 1)
	require.Equal(t, 0.5, billing.events["kling-image:job1"].BalanceCost)
	require.Equal(t, 1, billing.events["kling-image:job1"].ImageCount)
}
