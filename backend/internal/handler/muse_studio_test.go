//go:build unit

package handler

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestMuseStudioImageKeepalive(t *testing.T) {
	enableGrokMediaValidationTestScheduler(t)
	for _, tc := range []struct {
		path      string
		lateError bool
		beats     bool
		status    int
	}{
		{"/api/v1/image-studio/generations", false, true, 200},
		{"/api/v1/image-studio/edits", true, true, 200},
		{"/v1/images/generations", true, false, 502},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h, slots, _, up := newGrokMediaSlotHandler(t, false, false, service.PlatformMuse)
			synctest.Test(t, func(t *testing.T) {
				rec := httptest.NewRecorder()
				up.call = func(_ *http.Request, _ int64) (*http.Response, error) {
					// Cross the proxy's idle timeout without actually waiting two minutes.
					time.Sleep(126 * time.Second)
					synctest.Wait()
					require.Equal(t, tc.beats, rec.Flushed)
					if tc.beats {
						require.Equal(t, "no", rec.Header().Get("X-Accel-Buffering"))
						require.GreaterOrEqual(t, strings.Count(rec.Body.String(), "\n"), 8)
						require.Empty(t, strings.TrimSpace(rec.Body.String()))
					}
					if tc.lateError {
						return nil, errors.New("upstream disconnected")
					}
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"aW1hZ2U="}]}`))}, nil
				}
				router := gin.New()
				router.POST(tc.path, func(c *gin.Context) {
					defer func() {
						if tc.beats && tc.lateError {
							failures := service.GetOpsStreamErrors(c)
							require.Len(t, failures, 1)
							require.Equal(t, 502, failures[0].IntendedStatus)
							require.True(t, failures[0].NonStream)
						} else {
							require.Empty(t, service.GetOpsStreamErrors(c))
						}
					}()
					id := int64(24)
					c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 20, UserID: 10, GroupID: &id, Group: &service.Group{ID: id, Platform: service.PlatformMuse, AllowImageGeneration: true}, User: &service.User{ID: 10}})
					c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 10, Concurrency: 5})
					if tc.beats {
						c.Request.URL.Path = strings.Replace(tc.path, "/api/v1/image-studio/", "/v1/images/", 1)
						buf := InstallStudioAssetBuffer(c)
						defer FinalizeStudioAssetInline(c, buf)
					}
					c.Next()
				}, middleware.BillableUsageResponse(), h.GrokImages)
				req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{"model":"muse-image-2.0","prompt":"test","n":1,"image":{"url":"data:image/png;base64,AAAA"}}`))
				req.Header.Set("Content-Type", "application/json")
				router.ServeHTTP(rec, req)
				require.Equal(t, 1, up.calls, rec.Body.String())
				require.Equal(t, tc.status, rec.Code, rec.Body.String())
				if tc.lateError {
					require.JSONEq(t, `{"error":{"type":"upstream_error","message":"Upstream request failed"}}`, rec.Body.String())
				} else {
					require.Contains(t, rec.Body.String(), `"b64_json":"aW1hZ2U="`)
				}
				slots.assertReleased(t)
			})
		})
	}
}
