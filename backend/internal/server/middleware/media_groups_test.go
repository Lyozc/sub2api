//go:build unit

package middleware

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestMediaKeyScopeDoesNotMutateCredential(t *testing.T) {
	entry := &service.Group{ID: 7, Platform: service.MediaVideo, Status: service.StatusActive}
	key := &service.APIKey{ID: 12, Group: entry, GroupID: &entry.ID, User: &service.User{ID: 77}, Quota: 13, QuotaUsed: 8}
	for _, tc := range []struct {
		platform                 string
		exclusive, enabled, want bool
	}{
		{service.PlatformFlow, false, true, true}, {service.PlatformKling, true, true, false},
		{service.PlatformOpenAI, false, true, false}, {service.PlatformMuse, false, false, false},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/videos", nil)
		target := &service.Group{ID: 9, Platform: tc.platform, IsExclusive: tc.exclusive, Status: service.StatusActive, AllowImageGeneration: tc.enabled}
		SetMediaResolver(c, func(*gin.Context, *service.APIKey) *service.Group { return target })
		scoped := resolveMediaKey(c, key)
		require.Equal(t, tc.want, scoped != nil)
		require.Equal(t, !tc.want, c.IsAborted())
		require.Same(t, entry, key.Group)
		require.Equal(t, int64(7), *key.GroupID)
		if tc.want {
			require.Same(t, target, scoped.Group)
			require.Equal(t, key.ID, scoped.ID)
			require.Equal(t, key.QuotaUsed, scoped.QuotaUsed)
			require.Equal(t, key.Quota, scoped.Quota)
		}
	}
}

func TestMediaKeyAuthenticationUsesProviderPolicy(t *testing.T) {
	entry := &service.Group{ID: 70, Platform: service.MediaImage, Status: service.StatusActive, Hydrated: true}
	target := &service.Group{ID: 8, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, AllowImageGeneration: true, ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"gpt-image-2"}}}
	for _, tc := range []struct {
		status, model string
		want          int
	}{
		{service.StatusActive, "gpt-image-2", 200}, {service.StatusActive, "not-listed", 404},
		{service.StatusAPIKeyDisabled, "gpt-image-2", 401}, {service.StatusAPIKeyQuotaExhausted, "gpt-image-2", 429},
	} {
		cfg := &config.Config{RunMode: config.RunModeStandard}
		repo := &stubApiKeyRepo{getByKey: func(context.Context, string) (*service.APIKey, error) {
			return &service.APIKey{ID: 100, UserID: 7, User: &service.User{ID: 7, Status: service.StatusActive, Balance: 2}, Group: entry, GroupID: &entry.ID, Status: tc.status}, nil
		}}
		svc := service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg)
		r := gin.New()
		r.POST("/v1/images/generations", WithMediaResolver(func(*gin.Context, *service.APIKey) *service.Group { return target }), gin.HandlerFunc(NewAPIKeyAuthMiddleware(svc, nil, cfg)), GroupModelAllowlist(), func(c *gin.Context) {
			key, ok := GetAPIKeyFromContext(c)
			require.True(t, ok)
			require.Equal(t, int64(100), key.ID)
			require.Equal(t, target.ID, *key.GroupID)
			c.Status(200)
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(`{"model":"`+tc.model+`"}`))
		req.Header.Set("Authorization", "Bearer test-media-key")
		r.ServeHTTP(rec, req)
		require.Equal(t, tc.want, rec.Code, rec.Body.String())
	}
}
