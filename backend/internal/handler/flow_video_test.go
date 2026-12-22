package handler

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestFlowVideoKeyScope(t *testing.T) {
	gid := int64(1)
	key := &service.APIKey{User: &service.User{ID: 3}, GroupID: &gid, Group: &service.Group{ID: gid, Platform: service.PlatformFlow, AllowImageGeneration: true}}
	for _, tc := range []struct {
		platform     string
		uid          int64
		media, allow bool
	}{
		{service.PlatformFlow, 3, true, true}, {service.PlatformOpenAI, 3, true, false},
		{service.PlatformFlow, 4, true, false}, {service.PlatformFlow, 3, false, false},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		key.Group.Platform = tc.platform
		key.Group.AllowImageGeneration = tc.media
		c.Set(string(middleware.ContextKeyAPIKey), key)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: tc.uid})
		_, _, ok := flowAuth(c)
		require.Equal(t, tc.allow, ok)
	}
}

func TestFlowVideoPrivateReceipt(t *testing.T) {
	for _, phase := range []string{"processing", "completed", "failed"} {
		out := flowResponse(service.FlowTask{ID: "flow_example", URL: "https://example.org/private.mp4?secret=value", MediaID: "opaque-id", Status: phase, AccountID: 12345})
		data, err := json.Marshal(out)
		require.NoError(t, err)
		for _, secret := range []string{"example.org", "secret", "opaque-id", "12345"} {
			require.NotContains(t, string(data), secret)
		}
		if phase == "completed" {
			require.Equal(t, "/v1/videos/flow_example/content", out["url"])
			require.Equal(t, true, out["can_extend"])
		} else {
			require.NotContains(t, out, "url")
		}
	}
}
