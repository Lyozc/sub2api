package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStudioAssetBuffer_FlushesLeadingJSONKeepaliveHeartbeats(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/image-studio/generations", nil)

	assetBuf := handler.InstallStudioAssetBuffer(c)
	stop := service.StartOpenAIImagesJSONKeepalive(c, 5*time.Millisecond)
	defer stop()

	require.Eventually(t, func() bool {
		return rec.Flushed && rec.Body.Len() > 0
	}, 250*time.Millisecond, 2*time.Millisecond)

	// Heartbeat padding alone must not look like committed payload to failover checks.
	require.Equal(t, -1, service.OpenAIImagesJSONKeepaliveAdjustedWrittenSize(c))
	require.Equal(t, "no", rec.Header().Get("X-Accel-Buffering"))

	stop()
	c.Data(http.StatusOK, "application/json", []byte(`{"created":1,"data":[{"b64_json":"aGVsbG8="}]}`))
	handler.FinalizeStudioAssetInline(c, assetBuf)

	require.Equal(t, http.StatusOK, rec.Code)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &decoded))
	dataArr, ok := decoded["data"].([]any)
	require.True(t, ok)
	require.Len(t, dataArr, 1)
}
