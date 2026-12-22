package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type studioModelsUserRepoStub struct{ service.UserRepository }

func (studioModelsUserRepoStub) GetByID(_ context.Context, id int64) (*service.User, error) {
	return &service.User{ID: id, Status: service.StatusActive}, nil
}

type studioModelsGroupRepoStub struct {
	service.GroupRepository
	groups []service.Group
}

func (s studioModelsGroupRepoStub) ListActive(context.Context) ([]service.Group, error) {
	return s.groups, nil
}

type studioModelsSubscriptionRepoStub struct {
	service.UserSubscriptionRepository
}

func (studioModelsSubscriptionRepoStub) ListActiveByUserID(context.Context, int64) ([]service.UserSubscription, error) {
	return nil, nil
}

type studioModelForTest struct {
	ID        string `json:"id"`
	GroupID   int64  `json:"group_id"`
	GroupName string `json:"group_name"`
	Platform  string `json:"platform"`
}

type studioModelsEndpointForTest struct {
	name            string
	groupPlatform   string
	accountPlatform string
	model           string
	handle          func(*GatewayHandler, *gin.Context, *service.APIKeyService)
}

var studioModelsEndpointsForTest = []studioModelsEndpointForTest{
	{"image/openai", service.PlatformOpenAI, service.PlatformOpenAI, "gpt-image-1", (*GatewayHandler).ImageStudioModels},
	{"image/grok", service.PlatformGrok, service.PlatformGrok, "grok-imagine-image", (*GatewayHandler).ImageStudioModels},
	{"video/grok", service.PlatformGrok, service.PlatformGrok, "grok-imagine-video", videoStudioModelsForTest},
	{"video/composite", service.PlatformComposite, service.PlatformGrok, "grok-imagine-video", videoStudioModelsForTest},
	{"video/kling", service.PlatformKling, service.PlatformKling, "kling-v3", videoStudioModelsForTest},
}

func videoStudioModelsForTest(h *GatewayHandler, c *gin.Context, keys *service.APIKeyService) {
	h.VideoStudioModels(c, keys, nil)
}

func TestStudioModels_PublicCatalogOnlyListsBoundGroup(t *testing.T) {
	group := studioGroupForTest(10, "Kling", service.PlatformKling)
	group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"kling-v3", "kolors"}}
	h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		10: {{ID: 1, Platform: service.PlatformKling}},
		11: {{ID: 2, Platform: service.PlatformMuse}},
	}})
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/video-models", nil)
	c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{UserID: 7, GroupID: &group.ID, Group: &group})
	h.VideoAPIModels(c, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	var reply struct{ Data []map[string]any }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &reply))
	require.Len(t, reply.Data, 1)
	require.Equal(t, "kling-v3", reply.Data[0]["id"])
	require.Equal(t, "kling", reply.Data[0]["provider"])
	require.NotNil(t, reply.Data[0]["capabilities"])
	require.NotContains(t, reply.Data[0], "group_id")
}

func TestStudioModels_KlingVideoCatalogExcludesImageModels(t *testing.T) {
	endpoint := studioModelsEndpointsForTest[len(studioModelsEndpointsForTest)-1]
	group := studioGroupForTest(10, "Kling", service.PlatformKling)
	for _, mapping := range []map[string]any{nil, {"kling-v3": "kling-v3", "kling-image-v3": "image", "kolors": "kolors", "kling-4.0": "kling-4.0"}} {
		got := listStudioModelsForTest(t, endpoint, []service.Group{group}, map[int64][]service.Account{
			10: {{ID: 1, Platform: service.PlatformKling, Credentials: map[string]any{"model_mapping": mapping}}},
		})
		require.NotEmpty(t, got)
		ids := make([]string, 0, len(got))
		for _, model := range got {
			require.True(t, service.IsKlingVideoModel(model.ID), model.ID)
			require.Equal(t, int64(10), model.GroupID)
			ids = append(ids, model.ID)
		}
		require.Contains(t, ids, "kling-v3")
		require.Contains(t, ids, "kling-4.0")
	}
}

func listStudioModelsForTest(t *testing.T, endpoint studioModelsEndpointForTest, groups []service.Group, accounts map[int64][]service.Account) []studioModelForTest {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{byGroup: accounts})
	apiKeys := service.NewAPIKeyService(nil, studioModelsUserRepoStub{}, studioModelsGroupRepoStub{groups: groups}, studioModelsSubscriptionRepoStub{}, nil, nil, nil)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/studio/models", nil)
	c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 7})
	endpoint.handle(h, c, apiKeys)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var response struct {
		Object string               `json:"object"`
		Data   []studioModelForTest `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "list", response.Object)
	return response.Data
}

func studioGroupForTest(id int64, name, platform string) service.Group {
	return service.Group{ID: id, Name: name, Platform: platform, Status: service.StatusActive, AllowImageGeneration: true}
}

func TestStudioModels_EmptyGroupDoesNotClaimHealthyGroupModels(t *testing.T) {
	for _, endpoint := range studioModelsEndpointsForTest {
		t.Run(endpoint.name, func(t *testing.T) {
			for _, unavailable := range []struct {
				name     string
				accounts []service.Account
			}{
				{name: "no schedulable accounts"},
				{name: "only unrelated platform", accounts: []service.Account{{ID: 1, Platform: service.PlatformAnthropic}}},
			} {
				t.Run(unavailable.name, func(t *testing.T) {
					groups := []service.Group{
						studioGroupForTest(10, "unavailable", endpoint.groupPlatform),
						studioGroupForTest(20, "healthy", endpoint.groupPlatform),
					}
					// An allowlist on the empty group must not recreate a claim either.
					groups[0].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{endpoint.model}}
					got := listStudioModelsForTest(t, endpoint, groups, map[int64][]service.Account{
						10: unavailable.accounts,
						20: {{ID: 2, Platform: endpoint.accountPlatform, Credentials: map[string]any{
							"model_mapping": map[string]any{endpoint.model: "upstream-model"},
						}}},
					})
					require.Equal(t, []studioModelForTest{{ID: endpoint.model, GroupID: 20, GroupName: "healthy", Platform: endpoint.groupPlatform}}, got)
				})
			}
		})
	}
}

func TestStudioModels_AllGroupsEmptyReturnsEmptyList(t *testing.T) {
	for _, endpoint := range studioModelsEndpointsForTest {
		t.Run(endpoint.name, func(t *testing.T) {
			got := listStudioModelsForTest(t, endpoint, []service.Group{
				studioGroupForTest(10, "unavailable", endpoint.groupPlatform),
			}, nil)
			require.NotNil(t, got)
			require.Empty(t, got)
		})
	}
}

func TestStudioModels_ImageModelsPreservesSameModelAcrossGroups(t *testing.T) {
	endpoint := studioModelsEndpointsForTest[0]
	groups := []service.Group{
		studioGroupForTest(10, "standard", service.PlatformOpenAI),
		studioGroupForTest(20, "vip", service.PlatformOpenAI),
	}
	got := listStudioModelsForTest(t, endpoint, groups, map[int64][]service.Account{
		10: {{ID: 1, Platform: service.PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{"gpt-image-1": "gpt-image-1"}}}},
		20: {{ID: 2, Platform: service.PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{"gpt-image-1": "gpt-image-1"}}}},
	})
	require.Equal(t, []studioModelForTest{
		{ID: "gpt-image-1", GroupID: 10, GroupName: "standard", Platform: service.PlatformOpenAI},
		{ID: "gpt-image-1", GroupID: 20, GroupName: "vip", Platform: service.PlatformOpenAI},
	}, got)
}

func TestStudioModels_UnmappedAccountKeepsDefaultsAndAllowlist(t *testing.T) {
	for _, endpoint := range studioModelsEndpointsForTest {
		t.Run(endpoint.name, func(t *testing.T) {
			group := studioGroupForTest(10, "healthy", endpoint.groupPlatform)
			group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{endpoint.model}}
			got := listStudioModelsForTest(t, endpoint, []service.Group{group}, map[int64][]service.Account{
				10: {{ID: 1, Platform: endpoint.accountPlatform}},
			})
			require.Equal(t, []studioModelForTest{{ID: endpoint.model, GroupID: 10, GroupName: "healthy", Platform: endpoint.groupPlatform}}, got)
		})
	}
}

func TestStudioModels_VideoQuotesConfiguredSharedAndIndependentPrices(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, independent := range []bool{false, true} {
		t.Run(fmt.Sprint(independent), func(t *testing.T) {
			group := studioGroupForTest(25, "Kling", service.PlatformKling)
			group.RateMultiplier, group.VideoRateMultiplier, group.VideoRateIndependent = 2, 0.5, independent
			group.VideoModelPrices = map[string]map[string]float64{"kling-v4": {"720p": 0.2}, "kling-v4-pro": {"720p": 0.4}}
			h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
				25: {{ID: 1, Platform: service.PlatformKling, Credentials: map[string]any{"model_mapping": map[string]any{"kling-v4": "kling-v4"}}}},
			}})
			keys := service.NewAPIKeyService(nil, studioModelsUserRepoStub{}, studioModelsGroupRepoStub{groups: []service.Group{group}}, studioModelsSubscriptionRepoStub{}, nil, nil, nil)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/studio/models", nil)
			c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 7})
			h.VideoStudioModels(c, keys, nil)
			require.Equal(t, http.StatusOK, rec.Code)
			var response struct {
				Data []struct {
					ID     string             `json:"id"`
					Prices map[string]float64 `json:"unit_prices"`
					Pro    map[string]float64 `json:"pro_unit_prices"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
			require.Len(t, response.Data, 1)
			multiplier := 2.0
			if independent {
				multiplier = 0.5
			}
			require.InDelta(t, 0.2*multiplier, response.Data[0].Prices["720p"], 1e-9)
			require.InDelta(t, 0.4*multiplier, response.Data[0].Pro["720p"], 1e-9)
		})
	}
}
