//go:build unit

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestMediaEntryCatalogAndDispatch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groups := []service.Group{
		studioGroupForTest(10, "first", service.PlatformOpenAI),
		studioGroupForTest(11, "second", service.PlatformOpenAI),
		studioGroupForTest(20, "flow", service.PlatformFlow),
		studioGroupForTest(30, "hidden", service.PlatformGrok),
		studioGroupForTest(40, "muse", service.PlatformMuse),
		studioGroupForTest(50, "kling", service.PlatformKling),
		studioGroupForTest(90, "images", service.MediaImage),
		studioGroupForTest(91, "videos", service.MediaVideo),
	}
	price := 1.0
	for i := range groups {
		groups[i].RateMultiplier = 1
		groups[i].ImagePrice1K = &price
		groups[i].ImagePrice2K = &price
		groups[i].VideoPrice720P = &price
		groups[i].VideoPrice1080P = &price
	}
	groups[2].VideoModelPrices = map[string]map[string]float64{"veo-3.1-fast": {"720p": 10}}
	groups[0].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"nano-banana-3"}}
	groups[3].IsExclusive = true
	accounts := map[int64][]service.Account{}
	for i, ids := range [][]string{{"nano-banana-3", "banned-image"}, {"nano-banana-3", "gpt-image-2", "gpt-5"}, {"veo-3.1-fast"}, {"grok-imagine-video"}, {"muse-video", "muse-image"}, {"kling-v3"}} {
		g := groups[i]
		m := map[string]any{}
		for _, id := range ids {
			m[id] = id
		}
		accounts[g.ID] = []service.Account{{ID: g.ID, Platform: g.Platform, Credentials: map[string]any{"model_mapping": m}}}
	}
	accounts[50][0].Status = service.StatusActive
	accounts[50][0].Schedulable = true
	accounts[50][0].Type = service.AccountTypeAPIKey
	accounts[50][0].Credentials["api_key"] = "fake|test"
	accounts[20][0].Status = service.StatusActive
	accounts[20][0].Schedulable = true
	accounts[20][0].Type = service.AccountTypeAPIKey
	accounts[20][0].Credentials["api_key"] = "test-only"
	accounts[20][0].Credentials["base_url"] = "https://example.invalid"
	h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{byGroup: accounts})
	h.apiKeyService = service.NewAPIKeyService(nil, studioModelsUserRepoStub{}, studioModelsGroupRepoStub{groups: groups}, studioModelsSubscriptionRepoStub{}, nil, nil, nil)
	key := &service.APIKey{ID: 5, UserID: 7, Group: &groups[6]}
	r := gin.New()
	r.GET("/v1/models", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), key)
		require.True(t, h.MediaKeyModels(c))
	})
	for _, path := range []string{"/v1/images/generations", "/v1/images/edits", "/v1/videos", "/v1/videos/generations", "/v1/chat/completions"} {
		r.POST(path, func(c *gin.Context) {
			g := h.ResolveMediaGroup(c, key)
			if g == nil {
				if !c.IsAborted() {
					c.Status(404)
				}
				return
			}
			raw, err := c.GetRawData()
			require.NoError(t, err)
			require.NotEmpty(t, raw)
			c.JSON(200, g.ID)
		})
	}
	check := func(path, model, want string, status int) {
		t.Helper()
		var buf bytes.Buffer
		ct := "application/json"
		if path == "/v1/images/edits" {
			w := multipart.NewWriter(&buf)
			require.NoError(t, w.WriteField("model", model))
			ct = w.FormDataContentType()
			require.NoError(t, w.Close())
		} else {
			buf.WriteString(`{"model":"` + model + `"}`)
		}
		req := httptest.NewRequest(http.MethodPost, path, &buf)
		req.Header.Set("Content-Type", ct)
		req.Header.Set("X-Image-Studio-Group", "30")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, status, rec.Code, rec.Body.String())
		if want != "" {
			require.Equal(t, want, rec.Body.String())
		}
	}
	catalog := func() []string {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/models", nil))
		require.Equal(t, 200, rec.Code)
		require.NotContains(t, rec.Body.String(), "group_id")
		var result struct{ Data []struct{ ID string } }
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		var ids []string
		for _, m := range result.Data {
			ids = append(ids, m.ID)
		}
		return ids
	}
	require.ElementsMatch(t, []string{"nano-banana-3", "gpt-image-2", "muse-image"}, catalog())
	for _, tc := range []struct {
		gid  int64
		code int
	}{{11, 200}, {30, 404}, {999, 404}} {
		req := httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(`{"model":"nano-banana-3"}`))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req.WithContext(WithStudioMediaSource(req.Context(), tc.gid)))
		require.Equal(t, tc.code, rec.Code)
		if tc.code == 200 {
			require.Equal(t, "11", rec.Body.String())
		}
	}
	check("/v1/images/generations", "nano-banana-3", "10", 200)
	check("/v1/images/edits", "gpt-image-2", "11", 200)
	check("/v1/images/generations", "muse-image", "40", 200)
	check("/v1/images/generations", "banned-image", "", 404)
	check("/v1/images/generations", "gpt-5", "", 404)
	check("/v1/images/generations", `nano-banana-3","model":"gpt-image-2`, "", 400)
	check("/v1/videos", "veo-3.1-fast", "", 403)
	check("/v1/chat/completions", "nano-banana-3", "", 403)
	key.Group = &groups[7]
	require.ElementsMatch(t, []string{"veo-3.1-fast", "muse-video", "kling-v3"}, catalog())
	check("/v1/videos", "veo-3.1-fast", "20", 200)
	check("/v1/videos/generations", "muse-video", "40", 200)
	check("/v1/videos", "kling-v3", "50", 200)
	check("/v1/videos", "grok-imagine-video", "", 404)
	check("/v1/images/generations", "gpt-image-2", "", 403)
	require.True(t, mediaOnlyGroup(&groups[0], groups))
	require.False(t, mediaOnlyGroup(&groups[1], groups))
	require.True(t, mediaOnlyGroup(&groups[2], groups))
}

func TestMediaEntryScope(t *testing.T) {
	for _, p := range []string{"/v1/videos/:request_id", "/v1/videos/:request_id/content", "/videos/generations/:request_id"} {
		require.Equal(t, "task", mediaRoute(service.MediaVideo, "GET", p))
		require.Empty(t, mediaRoute(service.MediaImage, "GET", p))
	}
	for _, kind := range []string{service.MediaImage, service.MediaVideo} {
		for _, path := range strings.Fields("/v1/responses /v1/messages /v1/files /v1/chat/completions /v1/embeddings") {
			require.Empty(t, mediaRoute(kind, "POST", path))
		}
	}
}

func TestMediaEntryVideoTaskOwnership(t *testing.T) {
	cache := &grokMediaSlotBindings{}
	gw := service.NewOpenAIGatewayService(nil, nil, nil, nil, nil, nil, cache, &config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h := &GatewayHandler{openAIGatewayService: gw}
	groups := []service.Group{
		studioGroupForTest(7, "muse", service.PlatformMuse),
		studioGroupForTest(9, "flow", service.PlatformFlow),
		studioGroupForTest(10, "kling", service.PlatformKling),
	}
	ctx := context.Background()
	resolve := func(key *service.APIKey, groups []service.Group, id string) *service.Group {
		match, err := h.mediaTaskSource(ctx, key, groups, id)
		require.NoError(t, err)
		return match
	}
	key := &service.APIKey{UserID: 8, ID: 1}
	const flow = "flow_1234567890abcdef1234567890abcdef"
	const dreamina = "00000000-1111-2222-3333-444444444444"
	// Legacy Redis receipts remain retrievable after the SQL migration.
	require.NoError(t, cache.SetGrokVideoPendingBilling(ctx, "flow:9:8:"+flow, []byte(`{"ID":"flow_1234567890abcdef1234567890abcdef","Model":"veo-3.1-fast","Status":"completed"}`), 0))
	require.NoError(t, gw.BindGrokMediaVideoRequestAccount(ctx, &groups[2].ID, "original", 8, 99, 11))
	require.NoError(t, gw.StoreDreaminaStudioBinding(ctx, 10, 8, "task", dreamina, service.DreaminaStudioDraft{Media: "videos"}))
	for id, gid := range map[string]int64{flow: 9, "kling4:original": 10, "dreamina:" + dreamina: 10} {
		g := resolve(key, groups, id)
		require.NotNil(t, g, id)
		require.Equal(t, gid, g.ID)
		require.Nil(t, resolve(&service.APIKey{ID: 2, UserID: 11}, groups, id))
		require.Nil(t, resolve(key, groups[:1], id))
	}
	require.NoError(t, gw.BindGrokMediaVideoRequestAccount(ctx, &groups[0].ID, "original", 8, 1, 15))
	require.Nil(t, resolve(key, groups, "original"))
}

func TestMediaEntryImageTasksHonorKeyAndMediaKind(t *testing.T) {
	ctx := context.Background()
	cache := &grokMediaSlotBindings{}
	gw := service.NewOpenAIGatewayService(nil, nil, nil, nil, nil, nil, cache, &config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h := &GatewayHandler{openAIGatewayService: gw}
	groups := []service.Group{studioGroupForTest(10, "source", service.PlatformKling)}
	key := &service.APIKey{UserID: 8, ID: 2, Group: &service.Group{Platform: service.MediaImage}}
	const id = "00000000-1111-2222-3333-444444444444"
	require.NoError(t, gw.StoreDreaminaStudioBinding(ctx, 10, 8, "task", id, service.DreaminaStudioDraft{APIKeyID: 2, Media: "images"}))
	require.NoError(t, gw.StoreDreaminaStudioBinding(ctx, 10, 8, "kling-image", "job", klingImageReceipt{KeyID: 2, Model: "kolors"}))
	for _, task := range []string{dreaminaTaskPrefix + id, klingImageTaskPrefix + "job"} {
		found, err := h.mediaTaskSource(ctx, key, groups, task)
		require.NoError(t, err)
		require.NotNil(t, found)
		require.Equal(t, int64(10), found.ID)
		for _, other := range []*service.APIKey{
			{UserID: 9, ID: 2, Group: key.Group}, {UserID: 8, ID: 3, Group: key.Group}, {UserID: 8, ID: 2, Group: &service.Group{Platform: service.MediaVideo}},
		} {
			found, err = h.mediaTaskSource(ctx, other, groups, task)
			require.NoError(t, err)
			require.Nil(t, found)
		}
	}
	require.Equal(t, "asset", mediaRoute(service.MediaVideo, "POST", "/v1/videos/assets"))
	require.Empty(t, mediaRoute(service.MediaImage, "POST", "/v1/videos/assets"))
	require.Empty(t, mediaRoute(service.MediaVideo, "GET", "/v1/images/generations/:request_id/content"))
}

func TestMediaAdmissionPreservesBodyAndRejectsUnpricedTiers(t *testing.T) {
	for _, tc := range []struct {
		platform, input string
		allow           bool
	}{
		{"openai", `{"size":"3840x2160"}`, false},
		{"openai", `{"size":"1024x1024"}`, true},
		{"grok", `{"resolution":"1k"}`, true},
		{"grok", `{"resolution":"2k","size":"1024x1024"}`, false},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(tc.input))
		c.Request.Header.Set("Content-Type", "application/json")
		require.Equal(t, tc.allow, admitImageOption(c, mediaModel{Platform: tc.platform, UnitPrices: map[string]float64{"1k": 0.5}}))
		raw, err := c.GetRawData()
		require.NoError(t, err)
		require.Equal(t, tc.input, string(raw))
	}
}
