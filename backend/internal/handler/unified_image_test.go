//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBindKlingImageRejectsMissingOrInvalidModel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
	}{
		{"missing", nil},
		{"wrong type", "kling-image-v4_0"},
		{"no price", mediaModel{ID: "kling-image-v4_0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
			if tc.value != nil {
				c.Set(mediaModelKey, tc.value)
			}
			price := 1.0
			key := &service.APIKey{Group: &service.Group{ImagePrice2K: &price}}
			h := &OpenAIGatewayHandler{}
			h.bindKlingImage(c, key, &service.Account{}, &service.KlingTaskResult{TaskID: "task-1"},
				"kling-image-v4_0", nil, service.KlingRequestUsage{ImageInputSize: "2K"})
			require.Equal(t, http.StatusBadGateway, rec.Code)
			require.Contains(t, rec.Body.String(), "Unable to verify the image receipt")
			require.NotContains(t, rec.Body.String(), "task-1")
		})
	}
}

func TestUnifiedImageRequestRetainsTierAndRatio(t *testing.T) {
	item := mediaModel{ID: "kling-image-v4_0", Provider: service.PlatformKling, ImageCapabilities: service.KlingImageCapabilities("kling-image-v4_0")}
	for _, tc := range []struct{ input, rate, ratio string }{
		{"", "2k", "1:1"},
		{`,"size":"2048x1152"`, "2k", "16:9"},
		{`,"size":"3840x2160"`, "4k", "16:9"},
		{`,"resolution":"8K","aspect_ratio":"9:16"`, "8k", "9:16"},
	} {
		in, err := parseUnifiedImageInput([]byte(`{"model":"kling-image-v4_0","prompt":"test"`+tc.input+`}`), item)
		require.NoError(t, err)
		require.Equal(t, tc.rate, in.Resolution)
		require.Equal(t, tc.ratio, in.Ratio)
	}
	for _, param := range []string{`"size":"1k"`, `"size":"3840x2160","resolution":"2k"`, `"n":3`, `"image":"url"`, `"size":"invalid"`, `"aspect_ratio":"1:99"`, `"size":"2048x1152","aspect_ratio":"9:16"`, `"quality":"xhigh"`} {
		_, err := parseUnifiedImageInput([]byte(`{"model":"kling-image-v4_0","prompt":"test",`+param+`}`), item)
		require.Error(t, err, param)
	}
}

func TestMediaCatalogUsesOnlyAuthorizedPricedSources(t *testing.T) {
	t.Setenv("SUB2API_MEDIA_IMAGE_SOURCES", "")
	g := []service.Group{studioGroupForTest(1, "测试", service.PlatformOpenAI), studioGroupForTest(2, "生图模型", service.PlatformOpenAI), studioGroupForTest(3, "standby", service.PlatformOpenAI), studioGroupForTest(4, "images", service.MediaImage), studioGroupForTest(5, "videos", service.MediaVideo)}
	for i := range g {
		g[i].RateMultiplier = 1
	}
	regular, other := 0.5, 1.5
	g[0].ImagePrice1K = &other
	g[1].ImagePrice1K = &regular
	g[1].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"gpt-image-2.6-sunburst", "nano-banana-3", "veo-3.1-fast", "omni-1.2-flash"}}
	require.True(t, mediaOnlyGroup(&g[0], g))
	require.True(t, mediaOnlyGroup(&g[1], g))
	g[1].ModelAllowlist.Models = append(g[1].ModelAllowlist.Models, "gpt-5")
	require.False(t, mediaOnlyGroup(&g[1], g))
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{}}
	for _, group := range g[:3] {
		repo.byGroup[group.ID] = []service.Account{{ID: group.ID, Platform: group.Platform, Credentials: map[string]any{"model_mapping": map[string]any{"gpt-image-2.6-sunburst": "gpt-image-2.6-sunburst"}}}}
	}
	h := newGatewayModelsHandlerForTest(repo)
	for _, sources := range [][]service.Group{g[:3], {g[2], g[0], g[1]}} {
		catalog := h.imageCatalog(context.Background(), sources, 7, true)
		require.Len(t, catalog, 1)
		require.Equal(t, int64(2), catalog[0].GroupID)
		require.Equal(t, 0.5, catalog[0].UnitPrices["1k"])
	}
	t.Setenv("SUB2API_MEDIA_IMAGE_SOURCES", "99,3")
	require.Empty(t, h.imageCatalog(context.Background(), g, 7, true), "an unpriced or unavailable source cannot fall back to another group")
	g[2].ImagePrice1K = &other
	require.Equal(t, int64(3), h.imageCatalog(context.Background(), g, 7, true)[0].GroupID)
}

func TestMediaFlowCatalogChecksAccountExtensionAndPrice(t *testing.T) {
	t.Setenv("SUB2API_MEDIA_VIDEO_SOURCES", "")
	group := studioGroupForTest(28, "Google Flow", service.PlatformFlow)
	group.RateMultiplier = 1
	const base = "omni-1.2-flash"
	group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{base, base + "-extend"}}
	account := func(id int64, models ...string) service.Account {
		mapping := map[string]any{}
		for _, m := range models {
			mapping[m] = m
		}
		return service.Account{ID: id, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Platform: service.PlatformFlow, Credentials: map[string]any{"base_url": "https://example.invalid", "api_key": "test-only", "model_mapping": mapping}}
	}
	catalog := func(accounts ...service.Account) []mediaModel {
		h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{28: accounts}})
		return h.videoCatalog(context.Background(), []service.Group{group}, 7, nil)
	}
	require.Empty(t, catalog(account(1, base)))
	group.VideoModelPrices = map[string]map[string]float64{base: {"360p": 5}}
	require.Empty(t, catalog())
	for _, items := range [][]mediaModel{catalog(account(1, base), account(2, base+"-extend")), catalog(account(1))} {
		require.Len(t, items, 1)
		require.NotContains(t, items[0].Capabilities, "extend")
		require.Equal(t, []string{"360p"}, items[0].Capabilities["t2v"].Resolutions)
		require.Equal(t, "360p", items[0].Capabilities["t2v"].DefaultResolution)
	}
	item := catalog(account(1, base, base+"-extend"))[0]
	require.Equal(t, 5.0, item.UnitPrices["360p"])
	require.Equal(t, []string{"360p"}, item.Capabilities["extend"].Resolutions)
	group.ModelAllowlist.Models = []string{base}
	require.NotContains(t, catalog(account(1, base, base+"-extend"))[0].Capabilities, "extend")
}

func TestMediaKlingImageCatalogHonorsMappingAndPrices(t *testing.T) {
	g := studioGroupForTest(9, "Kling", service.PlatformKling)
	g.RateMultiplier = 1
	rate := 1.5
	g.ImagePrice4K = &rate
	a := service.Account{ID: 21, Platform: service.PlatformKling, Status: service.StatusActive, Schedulable: true, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fake|test", "model_mapping": map[string]any{"kling-image-v4_0": "kling-image-v4_0", "kling-v4": "kling-v4", "kolors": "kolors"}}}
	h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{9: {a}}})
	items := h.imageCatalog(context.Background(), []service.Group{g}, 7, true)
	require.Len(t, items, 1)
	require.Equal(t, "kling-image-v4_0", items[0].ID)
	require.Equal(t, []string{"4k"}, items[0].ImageCapabilities.Resolutions)
	require.Equal(t, "4k", items[0].ImageCapabilities.DefaultResolution)
	require.Equal(t, rate, items[0].UnitPrices["auto"])
}
