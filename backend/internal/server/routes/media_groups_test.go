//go:build unit

package routes

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type mediaEntryTestGroups struct {
	service.GroupRepository
	groups []service.Group
}

func (r mediaEntryTestGroups) ListActive(context.Context) ([]service.Group, error) {
	return r.groups, nil
}

type mediaEntryTestSubscriptions struct {
	service.UserSubscriptionRepository
}

func (mediaEntryTestSubscriptions) ListActiveByUserID(context.Context, int64) ([]service.UserSubscription, error) {
	return nil, nil
}

type mediaEntryTestUser struct{ service.UserRepository }

func (mediaEntryTestUser) GetByID(_ context.Context, uid int64) (*service.User, error) {
	return &service.User{ID: uid, Status: service.StatusActive, Balance: 10}, nil
}

type mediaEntryTestKeys struct {
	service.APIKeyRepository
	key service.APIKey
}

func (r mediaEntryTestKeys) ListByUserID(_ context.Context, uid int64, _ pagination.PaginationParams, filter service.APIKeyListFilters) ([]service.APIKey, *pagination.PaginationResult, error) {
	if filter.GroupID == nil || *filter.GroupID != *r.key.GroupID || uid != r.key.UserID {
		return nil, nil, service.ErrGroupNotAllowed
	}
	return []service.APIKey{r.key}, nil, nil
}
func (r mediaEntryTestKeys) GetByKeyForAuth(_ context.Context, key string) (*service.APIKey, error) {
	if key != r.key.Key {
		return nil, service.ErrAPIKeyNotFound
	}
	return &r.key, nil
}
func (mediaEntryTestKeys) UpdateLastUsed(context.Context, int64, time.Time) error { return nil }

func TestMediaEntryStudioSharesKeyAcrossSources(t *testing.T) {
	entry := service.Group{ID: 70, Platform: service.MediaVideo, Status: service.StatusActive, Hydrated: true}
	groups := []service.Group{entry,
		{ID: 9, Platform: service.PlatformFlow, Status: service.StatusActive, AllowImageGeneration: true, Hydrated: true},
		{ID: 12, Platform: service.PlatformKling, Status: service.StatusActive, AllowImageGeneration: true, Hydrated: true},
		{ID: 15, Platform: service.PlatformMuse, Status: service.StatusActive, AllowImageGeneration: true, IsExclusive: true},
		{ID: 18, Platform: service.PlatformOpenAI, Status: service.StatusActive, AllowImageGeneration: true}}
	user, _ := mediaEntryTestUser{}.GetByID(context.Background(), 7)
	repo := mediaEntryTestKeys{key: service.APIKey{ID: 47, Key: "test-shared-video", UserID: 7, User: user, Status: service.StatusActive, Group: &entry, GroupID: &entry.ID}}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	keys := service.NewAPIKeyService(repo, mediaEntryTestUser{}, mediaEntryTestGroups{groups: groups}, mediaEntryTestSubscriptions{}, nil, nil, cfg)
	r := gin.New()
	r.POST("/api/v1/video-studio/generations", func(c *gin.Context) {
		k, err := studioMediaKey(c, keys, 7, service.MediaVideo, c.GetHeader("X-Video-Studio-Group"), false, func(c *gin.Context, key *service.APIKey) *service.Group {
			if c.GetHeader("X-Video-Studio-Group") == "12" {
				return &groups[2]
			}
			return &groups[1]
		})
		if err != nil {
			c.AbortWithStatus(403)
			return
		}
		c.Request.Header.Set("Authorization", "Bearer "+k.Key)
	}, gin.HandlerFunc(middleware.NewAPIKeyAuthMiddleware(keys, nil, cfg)), func(c *gin.Context) {
		k, ok := middleware.GetAPIKeyFromContext(c)
		require.True(t, ok)
		require.Equal(t, int64(47), k.ID)
		require.Equal(t, service.MediaVideo, entry.Platform)
		c.String(200, "%d", *k.GroupID)
	})
	for _, hint := range []string{"9", "12", "15", "18", "-1", "unknown"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/video-studio/generations", nil)
		req.Header.Set("X-Video-Studio-Group", hint)
		r.ServeHTTP(rec, req)
		if hint == "9" || hint == "12" {
			require.Equal(t, 200, rec.Code, rec.Body.String())
			require.Equal(t, hint, rec.Body.String())
		} else {
			require.Equal(t, 403, rec.Code)
		}
	}
}
