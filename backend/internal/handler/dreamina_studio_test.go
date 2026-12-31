//go:build unit

package handler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDreaminaContentForwardsCallerIndexRangeAndBillsDeliveredOutputs(t *testing.T) {
	const id = "6cd59163-77b2-39a7-a79f-0cd45ac8d0d7"
	video := "\x00\x00\x00\x14ftypisom\x00\x00\x02\x00isom\x00\x00\x00\x0cmdatdata" + strings.Repeat("v", 32)
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Default.RateMultiplier = 1
	repo := mediaKlingRepo{grokMediaSlotRepo{openAIImagesFailoverAccountRepo: openAIImagesFailoverAccountRepo{accounts: []service.Account{{
		ID: 1, Platform: service.PlatformKling, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 10, GroupIDs: []int64{24},
		Credentials: map[string]any{"api_key": "access|secret", "base_url": "https://relay.example.invalid"},
	}}}}}
	billing := &mediaDebitRecorder{events: map[string]service.UsageBillingCommand{}}
	// Same hash as the Kling relay: user 10, key 20, group 24.
	caller := sha256.Sum256([]byte("sub2api:10:20:24"))
	var contentRequests []string
	transport := &grokMediaSlotUpstream{call: func(req *http.Request, _ int64) (*http.Response, error) {
		require.Equal(t, hex.EncodeToString(caller[:]), req.Header.Get("X-Video2api-Caller"))
		if !strings.HasSuffix(req.URL.Path, "/content") {
			// Two outputs were requested and one was delivered.
			status := `{"id":"` + id + `","model":"seedance_2.0_mini","status":"succeeded","relay":{"phase":"succeeded","outputs":2,"resource_id":"r0","resources":["r0"]}}`
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(status))}, nil
		}
		contentRequests = append(contentRequests, req.URL.RawQuery+"|"+req.Header.Get("Range"))
		part := video[4:14]
		return &http.Response{StatusCode: http.StatusPartialContent, ContentLength: int64(len(part)), Body: io.NopCloser(strings.NewReader(part)), Header: http.Header{
			"Content-Type": {"video/mp4"}, "Accept-Ranges": {"bytes"}, "Content-Range": {fmt.Sprintf("bytes 4-13/%d", len(video))},
		}}, nil
	}}
	svc := service.NewOpenAIGatewayService(repo, &klingStudioUsageRepo{}, billing, nil, nil, nil, &grokMediaSlotBindings{}, cfg, nil, nil, service.NewBillingService(cfg, nil), nil, &service.BillingCacheService{}, transport, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
	h := &OpenAIGatewayHandler{gatewayService: svc}

	ctx := context.Background()
	unit, total := 0.25, 2.0 // 0.25 per second, 4 seconds, two outputs
	plan := `{"model":"seedance_2.0_mini","content":[{"type":"text","text":"paper boat"}],"resolution":"720p","duration":4,"ratio":"16:9","count":2}`
	require.NoError(t, svc.StoreDreaminaStudioBinding(ctx, 24, 10, "task", id, service.DreaminaStudioDraft{
		APIKeyID: 20, Media: "videos", AccountID: 1, Key: "sub2api:draft", Plan: json.RawMessage(plan), UnitPrice: &unit, Total: &total, CreatedAt: time.Now(),
	}))
	request := func(target string) *httptest.ResponseRecorder {
		c, w := grokMediaSlotContext(ctx, false)
		key, _ := middleware.GetAPIKeyFromContext(c)
		key.Group.Platform = service.PlatformKling
		c.Request = httptest.NewRequest(http.MethodGet, target, nil)
		c.Request.Header.Set("Range", "bytes=4-13")
		c.Params = gin.Params{{Key: "request_id", Value: id}}
		h.DreaminaTask(c, "videos", true)
		return w
	}

	w := request("/dreamina/v1/videos/" + id + "/content?index=1")
	require.Equal(t, http.StatusPartialContent, w.Code, w.Body.String())
	require.Equal(t, video[4:14], w.Body.String())
	require.Equal(t, fmt.Sprintf("bytes 4-13/%d", len(video)), w.Header().Get("Content-Range"))
	require.Equal(t, "bytes", w.Header().Get("Accept-Ranges"))
	require.Equal(t, "10", w.Header().Get("Content-Length"))
	require.Equal(t, []string{"index=1|bytes=4-13"}, contentRequests)

	// The quote reserved two outputs; only the delivered one is billed. Video
	// receipts are keyed "grok-video:dreamina-video:<id>" by RecordUsage.
	require.Len(t, billing.events, 1)
	for requestID, event := range billing.events {
		require.True(t, strings.HasSuffix(requestID, service.DreaminaStudioUsagePrefix+id), requestID)
		require.InDelta(t, 1.0, event.BalanceCost, 1e-9)
	}

	for _, index := range []string{"-1", "01", "16", "100", "x"} {
		w = request("/dreamina/v1/videos/" + id + "/content?index=" + index)
		require.Equal(t, http.StatusBadRequest, w.Code, index)
		require.Contains(t, w.Body.String(), "DREAMINA_INDEX_INVALID")
	}
	require.Len(t, contentRequests, 1)
	require.Len(t, billing.events, 1)
}

func TestDreaminaRelayParameterErrorsStayClientErrors(t *testing.T) {
	const refusal = `{"error":{"message":"count must be between 1 and 4 for this model","field":"count"}}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/dreamina/v1/videos", nil)
	writeDreaminaUpstreamError(c, &service.DreaminaUpstreamError{StatusCode: http.StatusBadRequest, Message: "count must be between 1 and 4 for this model", Body: json.RawMessage(refusal)})
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.JSONEq(t, refusal, w.Body.String())

	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/dreamina/v1/videos", nil)
	writeDreaminaUpstreamError(c, &service.DreaminaUpstreamError{StatusCode: http.StatusBadRequest, Message: "Bad Request"})
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.NotContains(t, w.Body.String(), "DREAMINA_UNAVAILABLE")
}
