//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestImageStudioDeliveryAfterDisconnectIsScopedAndReadOnly(t *testing.T) {
	d := &ImageStudioDeliveries{}
	r := gin.New()
	uid := int64(1)
	const id = "bfb9a4b5-8748-4512-97a3-848435b0bca1"
	r.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: uid})
		c.Next()
	})
	r.GET("/submissions/:submission_id", d.Lookup)
	get := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/submissions/"+id, nil))
		return w
	}
	calls := 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.POST("/images", d.Capture, func(c *gin.Context) {
		d.Run(c, func(c *gin.Context) {
			calls++
			require.Equal(t, http.StatusAccepted, get().Code)
			cancel()
			require.NoError(t, c.Request.Context().Err())
			_, _ = c.Writer.WriteString(" \n")
			c.JSON(200, gin.H{"data": []gin.H{{"b64_json": "YWJj", "revised_prompt": "private"}}, "private": "secret"})
		})
	})
	post := func(ctx context.Context) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/images", nil).WithContext(ctx)
		req.Header.Set("X-Image-Submission-ID", id)
		r.ServeHTTP(w, req)
		return w
	}
	require.Equal(t, 200, post(ctx).Code)
	uid++
	require.Equal(t, 404, get().Code)
	uid--
	w := get()
	require.Equal(t, 200, w.Code)
	require.JSONEq(t, `{"data":[{"b64_json":"YWJj"}]}`, w.Body.String())
	require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
	require.Equal(t, 409, post(context.Background()).Code)
	require.Equal(t, 1, calls)
}
