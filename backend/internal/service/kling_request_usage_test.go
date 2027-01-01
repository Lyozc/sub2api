package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKlingPaidRequestUnits(t *testing.T) {
	orig := klingReferenceProbe
	t.Cleanup(func() { klingReferenceProbe = orig })
	var calls int
	klingReferenceProbe = func(_ context.Context, raw string) (float64, error) {
		require.Equal(t, "https://media.example/source", raw)
		calls++
		return 6.25, nil
	}
	for _, tc := range []struct {
		ep                                  KlingEndpoint
		model, body                         string
		seconds, count                      int
		resolution, inputSize, billingModel string
	}{
		{KlingEndpointKling4Omni, "kling-4.0", `{"contents":[{"type":"refer_image","id":"Image1","url":"test"},{"type":"feature_video","id":"Video1","url":"https://media.example/source"}]}`, 17, 0, "1080p", "", "kling-4.0"},
		{KlingEndpointFlashOmni, "kling-v4-flash", `{"contents":[{"type":"feature_video","id":"Video1","url":"https://media.example/source"}],"settings":{"duration":3}}`, 10, 0, "720p", "", "kling-v4-flash"},
		{KlingEndpointMotion, "kling-v3", `{"character_orientation":"video","image_url":"https://media.example/image","video_url":"https://media.example/source","duration":100}`, 7, 0, "720p", "", "kling-v3"},
		{KlingEndpointImagesGeneration, "kling-image-v4_0", `{"n":3,"resolution":"8k"}`, 0, 3, "", "8K", "kling-image-v4_0-8k"},
		{KlingEndpointImagesGeneration, "kolors-v4", `{"image_count":2}`, 0, 2, "", "2K", "kling-image-v4_0"},
	} {
		t.Run(string(tc.ep)+tc.resolution, func(t *testing.T) {
			usage, err := PrepareKlingUsage(context.Background(), tc.ep, tc.model, []byte(tc.body))
			require.NoError(t, err)
			require.Equal(t, tc.seconds, usage.VideoSeconds)
			require.Equal(t, tc.count, usage.ImageCount)
			require.Equal(t, tc.resolution, usage.VideoResolution)
			require.Equal(t, tc.inputSize, usage.ImageInputSize)
			require.Equal(t, tc.billingModel, usage.BillingModel)
		})
	}
	require.Equal(t, 3, calls)
	_, err := PrepareKlingUsage(context.Background(), KlingEndpointImagesGeneration, "kolors-v4", []byte(`{"n":1,"image_count":9}`))
	require.Error(t, err)
	_, err = PrepareKlingUsage(context.Background(), KlingEndpointKling4Omni, "kling-v4", []byte(`{"reference_media":[],"contents":[]}`))
	require.Error(t, err)
}

func TestKlingImage8KRequiresConfiguredPricingAndPreservesInput(t *testing.T) {
	s := &OpenAIGatewayService{}
	key := &APIKey{Group: &Group{}}
	require.False(t, s.Kling8KPriceConfigured(context.Background(), key))
	price := 0.3
	key.Group.ImagePrice4K = &price
	require.True(t, s.Kling8KPriceConfigured(context.Background(), key))
	request := &OpenAIForwardResult{ImageCount: 3, BillingModel: "kling-image-v4_0-8k", ImageInputSize: "8K"}
	ApplyOpenAIImageBillingResolution(request)
	require.Equal(t, "8K", request.ImageInputSize)
	require.Equal(t, "8K", request.ImageSize)
	s.billingService = &BillingService{}
	cost := s.calculateOpenAIImageCost(context.Background(), request.BillingModel, key, request, 1)
	require.InDelta(t, 0.9, cost.ActualCost, 1e-9, "legacy 4K+ group price")
	price8K := 0.5
	key.Group.ImagePrice8K = &price8K
	cost = s.calculateOpenAIImageCost(context.Background(), request.BillingModel, key, request, 1)
	require.InDelta(t, 1.5, cost.ActualCost, 1e-9, "explicit 8K group price")
	key.Group.ImagePrice4K = nil
	require.True(t, s.Kling8KPriceConfigured(context.Background(), key))
	key.Group.ImagePrice8K = nil
	resolved := &ResolvedPricing{RequestTiers: []PricingInterval{{TierLabel: "8K", PerRequestPrice: &price8K}}}
	require.Equal(t, "8K", klingImage8KPriceTier(key, resolved))
}

func TestKlingCallerResourceTransport(t *testing.T) {
	caller := strings.Repeat("b", 64)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, method, r.Method)
				require.Equal(t, "/v1/elements", r.URL.Path)
				require.Equal(t, caller, r.Header.Get("X-Kling-Caller"))
				w.WriteHeader(200)
				_, _ = io.WriteString(w, `{"code":0,"data":[]}`)
			}))
			defer server.Close()
			account := &Account{Platform: PlatformKling, Credentials: map[string]any{"api_key": "fixture|fixture", "base_url": server.URL}}
			c, w := gin.CreateTestContext(httptest.NewRecorder())
			_ = w
			c.Request = httptest.NewRequest(method, "/v1/elements", nil)
			c.Request.Header.Set("X-Kling-Caller", "incoming header")
			s := &OpenAIGatewayService{}
			_, err := s.ForwardKling(WithKlingCaller(context.Background(), caller), c, account, KlingEndpointElements, "", nil)
			require.NoError(t, err)
			_, err = s.ForwardKling(context.Background(), c, account, KlingEndpointElements, "", nil)
			require.Error(t, err)
		})
	}
}

func TestKlingNewRouteMappings(t *testing.T) {
	for ep, path := range map[KlingEndpoint]string{KlingEndpointMotion: "/v1/videos/motion-control", KlingEndpointQueryMotion: "/v1/videos/motion-control/job", KlingEndpointFlashOmni: "/omni-video/kling-4.0-flash", KlingEndpointFlashText: "/text-to-video/kling-4.0-flash", KlingEndpointFlashImage: "/image-to-video/kling-4.0-flash"} {
		require.Equal(t, path, klingPath(ep, "job"))
	}
}

func TestKlingNativeImage4Units(t *testing.T) {
	for _, tc := range []struct {
		settings string
		count    int
		size     string
	}{{`{}`, 1, "2K"}, {`{"n":2,"resolution":"4k"}`, 2, "4K"}, {`{"result_type":"series"}`, 4, "2K"}, {`{"result_type":"series","series_amount":"3","resolution":"8k"}`, 3, "8K"}} {
		usage, err := PrepareKlingUsage(context.Background(), KlingEndpointImage4Generation, "kling-image-v4_0", []byte(`{"settings":`+tc.settings+`}`))
		require.NoError(t, err)
		require.Equal(t, tc.count, usage.ImageCount)
		require.Equal(t, tc.size, usage.ImageInputSize)
	}
}

func TestKlingVideoMultiplicity(t *testing.T) {
	orig := klingReferenceProbe
	t.Cleanup(func() { klingReferenceProbe = orig })
	klingReferenceProbe = func(context.Context, string) (float64, error) { return 4.25, nil }
	for _, test := range []struct {
		ep   KlingEndpoint
		body string
	}{{KlingEndpointImage2Video, `{"duration":3,"video_count":3,"reference_media":[{"name":"video_1","url":"https://video.example/input"}]}`}, {KlingEndpointFlashOmni, `{"settings":{"duration":3,"n":3},"contents":[{"type":"feature_video","url":"https://video.example/input"}]}`}} {
		usage, err := PrepareKlingUsage(context.Background(), test.ep, "kling-v4-flash", []byte(test.body))
		require.NoError(t, err)
		require.Equal(t, 3, usage.VideoCount)
		require.Equal(t, 8, usage.VideoSeconds)
		require.Equal(t, 24, usage.VideoCount*usage.VideoSeconds)
	}
	for _, value := range []string{"-1", "5", "true", "1.5", `"2"`} {
		_, err := PrepareKlingUsage(context.Background(), KlingEndpointText2Video, "kling-v4", []byte(`{"video_count":`+value+`}`))
		require.Error(t, err)
	}
	_, err := PrepareKlingUsage(context.Background(), KlingEndpointMotion, "kling-v3", []byte(`{"video_count":2}`))
	require.Error(t, err)
}

func TestKlingMotionBilledUsingTrustedMetadata(t *testing.T) {
	body := []byte(`{"model":"kling-v3","video_mode":"motion","motion_id":"demo","image_url":"https://cdn.example/a.png","character_orientation":"video","resolution":"720p"}`)
	ep, raw, model, err := BuildKlingStudioRequest(body)
	require.NoError(t, err)
	require.Equal(t, KlingEndpointMotion, ep)
	_, err = PrepareKlingUsage(context.Background(), ep, model, raw)
	require.Error(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/motions/demo", r.URL.Path)
		_, _ = w.Write([]byte(`{"code":0,"data":{"duration_ms":10400}}`))
	}))
	defer server.Close()
	a := &Account{Platform: PlatformKling, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "ak|sk", "base_url": server.URL}}
	s := &OpenAIGatewayService{}
	ctx, err := s.KlingMediaContext(context.Background(), a, raw, true)
	require.NoError(t, err)
	u, err := PrepareKlingUsage(ctx, ep, model, raw)
	require.NoError(t, err)
	require.Equal(t, 11, u.VideoSeconds)
	_, err = PrepareKlingUsage(ctx, ep, model, []byte(strings.ReplaceAll(string(raw), `"video"`, `"image"`)))
	require.Error(t, err)
	q, id, err := ParseKlingStudioTaskID(KlingStudioTaskID(ep, "task"))
	require.NoError(t, err)
	require.Equal(t, KlingEndpointQueryMotion, q)
	require.Equal(t, "task", id)
}

func TestKlingElementDurationFromScopedLibrary(t *testing.T) {
	orig := klingReferenceProbe
	t.Cleanup(func() { klingReferenceProbe = orig })
	klingReferenceProbe = func(_ context.Context, url string) (float64, error) {
		require.Equal(t, "https://cdn.example/asset.mp4", url)
		return 3.7, nil
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "caller", r.Header.Get("X-Kling-Caller"))
		_, _ = w.Write([]byte(`{"code":0,"data":[{"id":"el-a","status":"ready","type":"video","video":"https://cdn.example/asset.mp4"}]}`))
	}))
	defer server.Close()
	s := &OpenAIGatewayService{}
	a := &Account{Platform: PlatformKling, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "ak|sk", "base_url": server.URL}}
	body := []byte(`{"duration":5,"elements":[{"id":"el-a","bindName":"actor"}]}`)
	ctx, err := s.KlingMediaContext(WithKlingCaller(context.Background(), "caller"), a, body, false)
	require.NoError(t, err)
	u, err := PrepareKlingUsage(ctx, KlingEndpointImage2Video, "kling-v4", body)
	require.NoError(t, err)
	require.Equal(t, 9, u.VideoSeconds)
	_, err = s.KlingMediaContext(ctx, a, []byte(`{"elements":[{"id":"not-owned"}]}`), false)
	require.Error(t, err)
}
