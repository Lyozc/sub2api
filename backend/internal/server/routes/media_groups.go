package routes

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// The group hint only selects among this user's eligible source groups. The
// credential stays the same when switching providers. Old tasks retain their
// saved group ID, even if today's default model routes somewhere else.
func studioMediaKey(c *gin.Context, keys *service.APIKeyService, uid int64, kind, hint string, dreamina bool, resolve middleware.MediaResolver) (*service.APIKey, error) {
	ctx := c.Request.Context()
	groups, err := keys.GetAvailableGroups(ctx, uid)
	if err != nil {
		return nil, err
	}
	var target *service.Group
	var gid int64
	if hint = strings.TrimSpace(hint); hint != "" {
		gid, err = strconv.ParseInt(hint, 10, 64)
		if err != nil || gid <= 0 {
			return nil, service.ErrGroupNotAllowed
		}
	}
	for i := range groups {
		g := &groups[i]
		if (gid == 0 || g.ID == gid) && service.MediaSource(g, kind) {
			target = g
			break
		}
	}
	if target == nil || dreamina && (gid == 0 || target.Platform != service.PlatformKling) {
		return nil, service.ErrGroupNotAllowed
	}
	if entry := service.MediaEntry(groups, kind); entry != nil {
		key, err := keys.EnsureMediaKey(ctx, uid, entry)
		if err != nil {
			return nil, err
		}
		middleware.SetMediaResolver(c, func(c *gin.Context, k *service.APIKey) *service.Group {
			if k.UserID != uid || k.ID != key.ID || k.Group.Platform != kind || k.Group.ID != entry.ID {
				return nil
			}
			// Asset uploads and existing Dreamina drafts have no model field.
			// Their handlers verify the group/user/relay binding and quote.
			if dreamina && (strings.HasSuffix(c.FullPath(), "/assets") && c.Query("model") == "" || c.Param("request_id") != "") {
				return target
			}
			if resolve == nil {
				return nil
			}
			source := resolve(c, k)
			if source == nil || gid != 0 && source.ID != gid {
				return nil
			}
			return source
		})
		return key, nil
	}
	return legacyStudioKey(ctx, keys, uid, kind, target.ID)
}

func legacyStudioKey(ctx context.Context, keys *service.APIKeyService, uid int64, kind string, gid int64) (*service.APIKey, error) {
	switch kind {
	case service.MediaImage:
		return keys.EnsureImageStudioKeyForGroup(ctx, uid, gid)
	case service.MediaVideo:
		return keys.EnsureVideoStudioKeyForGroup(ctx, uid, gid)
	default:
		return nil, fmt.Errorf("unknown studio media kind")
	}
}
