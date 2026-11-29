package handler

import (
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestKlingModelsHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &OpenAIGatewayHandler{}
	r := gin.New()
	r.GET("/models", h.KlingModels)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/models", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Body.String(); got == "" || !strings.Contains(got, "kling-v3") {
		t.Fatalf("model catalog missing kling-v3: %s", got)
	}
}

func TestKlingBillingAndForwardingUseSameJSON(t *testing.T) {
	b, err := readKlingJSONObject(strings.NewReader(`{"settings":{"n":1,"n":4},"unknown_id":12345678901234567891}`))
	require.NoError(t, err)
	require.Equal(t, int64(4), gjson.GetBytes(b, "settings.n").Int())
	require.Equal(t, "12345678901234567891", gjson.GetBytes(b, "unknown_id").Raw)
	for _, raw := range []string{`null`, `[1]`, `{} {}`, `{broken`} {
		_, err := readKlingJSONObject(strings.NewReader(raw))
		require.Error(t, err)
	}
}
