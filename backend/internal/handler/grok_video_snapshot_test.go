//go:build unit

package handler

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestGrokVideoCompletionPreservesPricingSnapshot(t *testing.T) {
	h, _, _, _ := newGrokMediaSlotHandler(t, false, false)
	c, _ := grokMediaSlotContext(context.Background(), false)
	key, _ := middleware.GetAPIKeyFromContext(c)
	ctx := c.Request.Context()
	const model = "grok-imagine-video-1.5"
	p := service.GrokVideoPendingBilling{Model: model, BillingModel: model, VideoResolution: "1080p", VideoDurationSeconds: 10}
	if err := h.gatewayService.StoreGrokVideoPendingBilling(ctx, "sample", 10, 20, p); err != nil {
		t.Fatal(err)
	}
	r := service.ExtractGrokVideoBillingFromStatusBody([]byte(`{"status":"done","video":{"url":"https://example.invalid/a.mp4"}}`), nil, "sample")
	if r == nil {
		t.Fatal("no response")
	}
	got := prepareGrokVideoCompletionBilling(ctx, h, zap.NewNop(), key, middleware.AuthSubject{UserID: 10}, "sample", r)
	if got == nil {
		t.Fatal("no billing")
	}
	if got.BillingModel != model {
		t.Error("original model lost")
	}
	alias := service.ExtractGrokVideoBillingFromStatusBody([]byte(`{"status":"done","request_id":"status-hop","model":"provider-variant","video":{"url":"https://example.invalid/a.mp4","duration":7}}`), nil, "second")
	require.NoError(t, h.gatewayService.StoreGrokVideoPendingBilling(ctx, "second", 10, 20, p))
	merged := prepareGrokVideoCompletionBilling(ctx, h, zap.NewNop(), key, middleware.AuthSubject{UserID: 10}, "second", alias)
	require.NotNil(t, merged)
	require.Equal(t, "provider-variant", merged.Model)
	require.Equal(t, service.StableGrokVideoBillingRequestID("second"), merged.RequestID)
	require.Equal(t, model, merged.BillingModel)
	require.Equal(t, 7, merged.VideoDurationSeconds)
	require.Nil(t, prepareGrokVideoCompletionBilling(ctx, h, zap.NewNop(), key, middleware.AuthSubject{UserID: 10}, "second", alias))
}
