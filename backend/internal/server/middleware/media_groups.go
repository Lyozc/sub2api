package middleware

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type MediaResolver func(*gin.Context, *service.APIKey) *service.Group

const mediaResolverKey = "sub2api.media_resolver"
const mediaResolvedKey = "sub2api.media_resolved"

func IsResolvedMediaKey(c *gin.Context) bool { return c.GetBool(mediaResolvedKey) }

// Only registered media routes may resolve an entry key. The callback runs
// after authentication and before subscription, quota and group middleware.
func SetMediaResolver(c *gin.Context, resolve MediaResolver) { c.Set(mediaResolverKey, resolve) }

func WithMediaResolver(resolve MediaResolver) gin.HandlerFunc {
	return func(c *gin.Context) { SetMediaResolver(c, resolve); c.Next() }
}

func resolveMediaKey(c *gin.Context, key *service.APIKey) *service.APIKey {
	if key.Group == nil || !service.IsMediaGroup(key.Group.Platform) {
		return key
	}
	value, _ := c.Get(mediaResolverKey)
	resolve, _ := value.(MediaResolver)
	if resolve == nil || key.Group.IsSubscriptionType() {
		AbortWithError(c, 403, "MEDIA_SCOPE", "This key is restricted to its media API")
		return nil
	}
	group := resolve(c, key)
	if c.IsAborted() {
		return nil
	}
	if group == nil {
		AbortWithError(c, 404, "MEDIA_NOT_FOUND", "Model or task unavailable for this key")
		return nil
	}
	if group == key.Group {
		return key
	} // catalog or key introspection
	if !service.MediaSource(group, key.Group.Platform) {
		AbortWithError(c, 403, "MEDIA_SCOPE", "Incompatible media group")
		return nil
	}
	scoped := *key
	scoped.Group = group
	scoped.GroupID = &group.ID
	if abortIfAPIKeyGroupUnavailable(c, &scoped) || abortIfAPIKeyGroupNotAllowed(c, &scoped) {
		return nil
	}
	c.Set(mediaResolvedKey, true)
	SetOpsFallbackAPIKey(c, &scoped)
	return &scoped
}

// Use the same JSON/multipart parser as the group allowlist. Body limits have
// already run. Reject ambiguity before looking up a provider or a price.
func MediaRequestModel(c *gin.Context) string {
	models, ok := groupModelAllowlistModelsFromBody(c)
	if !ok {
		return ""
	}
	if len(models) > 0 && strings.TrimSpace(models[0]) != "" {
		for _, model := range models[1:] {
			if model != models[0] {
				AbortWithError(c, http.StatusBadRequest, "AMBIGUOUS_MODEL", "Conflicting model fields")
				return ""
			}
		}
		return strings.TrimSpace(models[0])
	}
	AbortWithError(c, http.StatusBadRequest, "MODEL_REQUIRED", "A media model is required")
	return ""
}
