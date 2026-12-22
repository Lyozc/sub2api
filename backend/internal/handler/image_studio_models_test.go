package handler

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func f64ptr(v float64) *float64 { return &v }

func TestResolveImageStudioUnitPrices_IndependentImageMultiplier(t *testing.T) {
	ctx := context.Background()

	t.Run("uses independent image rate multiplier when enabled", func(t *testing.T) {
		userMultCalled := false
		g := &service.Group{
			ID:                   10,
			RateMultiplier:       1.0,
			ImageRateIndependent: true,
			ImageRateMultiplier:  3.0,
			ImagePrice1K:         f64ptr(0.10),
			ImagePrice2K:         f64ptr(0.20),
			ImagePrice4K:         f64ptr(0.40),
			ImagePrice8K:         f64ptr(0.80),
		}
		prices := resolveImageStudioUnitPrices(ctx, 7, g, func(context.Context, int64, int64, float64) float64 {
			userMultCalled = true
			return 1.0
		})
		require.False(t, userMultCalled, "independent image multiplier must not be overridden by user/group text multiplier")
		require.InDelta(t, 0.30, prices["1k"], 1e-9)
		require.InDelta(t, 0.60, prices["2k"], 1e-9)
		require.InDelta(t, 0.60, prices["auto"], 1e-9)
		require.InDelta(t, 1.20, prices["4k"], 1e-9)
		require.InDelta(t, 2.40, prices["8k"], 1e-9)
	})

	t.Run("allows zero independent image multiplier without defaulting to 1", func(t *testing.T) {
		g := &service.Group{
			ID:                   11,
			RateMultiplier:       2.0,
			ImageRateIndependent: true,
			ImageRateMultiplier:  0,
			ImagePrice1K:         f64ptr(0.10),
		}
		prices := resolveImageStudioUnitPrices(ctx, 7, g, nil)
		require.InDelta(t, 0.0, prices["1k"], 1e-9)
		require.InDelta(t, 0.0, prices["auto"], 1e-9)
	})

	t.Run("uses resolved user group multiplier when independent flag is off", func(t *testing.T) {
		g := &service.Group{
			ID:                   12,
			RateMultiplier:       1.0,
			ImageRateIndependent: false,
			ImageRateMultiplier:  5.0,
			ImagePrice1K:         f64ptr(0.10),
		}
		prices := resolveImageStudioUnitPrices(ctx, 7, g, func(context.Context, int64, int64, float64) float64 {
			return 0.5
		})
		require.InDelta(t, 0.05, prices["1k"], 1e-9)
		require.InDelta(t, 0.05, prices["auto"], 1e-9)
	})
}
