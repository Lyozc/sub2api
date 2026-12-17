package service

import "math"

const maxTokenMultiplier = 100.0

// TokenMultipliers is the per-request snapshot used to derive customer-facing
// token counts from the mutually exclusive raw token buckets.
type TokenMultipliers struct {
	Input         float64
	Output        float64
	CacheCreation float64
	CacheRead     float64
}

func DefaultTokenMultipliers() TokenMultipliers {
	return TokenMultipliers{Input: 1, Output: 1, CacheCreation: 1, CacheRead: 1}
}

// EffectiveTokenMultipliers returns the configured group policy. A Group built
// by legacy callers has no configured marker and therefore retains 1x behavior.
func (g *Group) EffectiveTokenMultipliers() TokenMultipliers {
	if g == nil || !g.TokenMultipliersConfigured {
		return DefaultTokenMultipliers()
	}
	return TokenMultipliers{
		Input:         normalizeTokenMultiplier(g.InputTokenMultiplier),
		Output:        normalizeTokenMultiplier(g.OutputTokenMultiplier),
		CacheCreation: normalizeTokenMultiplier(g.CacheCreationTokenMultiplier),
		CacheRead:     normalizeTokenMultiplier(g.CacheReadTokenMultiplier),
	}
}

// ConservativeTokenRevenueMultiplier is the guaranteed revenue factor before
// the request's token-bucket mix is known. Profit admission uses the lowest
// bucket multiplier so every possible token-only request remains protected.
func (g *Group) ConservativeTokenRevenueMultiplier() float64 {
	multipliers := g.EffectiveTokenMultipliers()
	return min(multipliers.Input, multipliers.Output, multipliers.CacheCreation, multipliers.CacheRead)
}

// ResolveBillableUsageTokens applies the configured group multipliers exactly
// once. Both billing and response rewriting must use this function so rounding
// cannot diverge between the charged amount and the usage returned downstream.
func ResolveBillableUsageTokens(raw UsageTokens, group *Group) (UsageTokens, TokenMultipliers) {
	multipliers := group.EffectiveTokenMultipliers()
	return ApplyTokenMultipliers(raw, multipliers), multipliers
}

// Round cumulative counts, then price only the new tokens at this turn's tier.
// Rounding each turn separately could charge two half-tokens as two whole ones
// while the request-level usage snapshot reports only one.
type turnTokenAccumulator struct {
	input, output, creation, read int
}

func (a *turnTokenAccumulator) next(raw UsageTokens, m TokenMultipliers) UsageTokens {
	delta := func(total *int, count int, multiplier float64) int {
		before := roundedTokenCount(*total, multiplier)
		*total = satAddInt(*total, max(0, count))
		return roundedTokenCount(*total, multiplier) - before
	}
	b := ApplyTokenMultipliers(raw, m)
	b.InputTokens = delta(&a.input, raw.InputTokens, m.Input)
	b.OutputTokens = delta(&a.output, raw.OutputTokens, m.Output)
	b.CacheReadTokens = delta(&a.read, raw.CacheReadTokens, m.CacheRead)
	b.CacheCreationTokens = delta(&a.creation, raw.CacheCreationTokens, m.CacheCreation)
	b.ImageInputTokens = min(b.InputTokens, b.ImageInputTokens)
	b.ImageOutputTokens = min(b.OutputTokens, b.ImageOutputTokens)
	b.ImageCacheReadTokens = min(b.CacheReadTokens, b.ImageCacheReadTokens)
	b.CacheCreation5mTokens, b.CacheCreation1hTokens = scaleCacheCreationBreakdown(raw, b.CacheCreationTokens, m.CacheCreation)
	b.CacheCreation30mTokens, b.CacheCreation12hTokens = scaleOpenAICacheCreationTTLBreakdown(raw, b.CacheCreationTokens)
	return b
}

// ApplyTokenMultipliers is the shared pure transformation for callers that
// already hold a persisted multiplier snapshot instead of a live Group.
func ApplyTokenMultipliers(raw UsageTokens, multipliers TokenMultipliers) UsageTokens {
	multipliers = TokenMultipliers{
		Input:         normalizeTokenMultiplier(multipliers.Input),
		Output:        normalizeTokenMultiplier(multipliers.Output),
		CacheCreation: normalizeTokenMultiplier(multipliers.CacheCreation),
		CacheRead:     normalizeTokenMultiplier(multipliers.CacheRead),
	}
	if raw.CacheCreationTokens <= 0 {
		cacheCreation5m, cacheCreation1h := normalizeCacheCreationBreakdown(raw)
		raw.CacheCreationTokens = cacheCreation5m + cacheCreation1h + max(raw.CacheCreation30mTokens, 0) + max(raw.CacheCreation12hTokens, 0)
	}
	billable := UsageTokens{
		InputTokens:          roundedTokenCount(raw.InputTokens, multipliers.Input),
		ImageInputTokens:     roundedTokenCount(raw.ImageInputTokens, multipliers.Input),
		OutputTokens:         roundedTokenCount(raw.OutputTokens, multipliers.Output),
		CacheCreationTokens:  roundedTokenCount(raw.CacheCreationTokens, multipliers.CacheCreation),
		CacheReadTokens:      roundedTokenCount(raw.CacheReadTokens, multipliers.CacheRead),
		ImageCacheReadTokens: roundedTokenCount(raw.ImageCacheReadTokens, multipliers.CacheRead),
		ImageOutputTokens:    roundedTokenCount(raw.ImageOutputTokens, multipliers.Output),
	}
	if billable.ImageInputTokens > billable.InputTokens {
		billable.ImageInputTokens = billable.InputTokens
	}
	if billable.ImageOutputTokens > billable.OutputTokens {
		billable.ImageOutputTokens = billable.OutputTokens
	}
	if billable.ImageCacheReadTokens > billable.CacheReadTokens {
		billable.ImageCacheReadTokens = billable.CacheReadTokens
	}
	billable.CacheCreation5mTokens, billable.CacheCreation1hTokens =
		scaleCacheCreationBreakdown(raw, billable.CacheCreationTokens, multipliers.CacheCreation)
	billable.CacheCreation30mTokens, billable.CacheCreation12hTokens =
		scaleOpenAICacheCreationTTLBreakdown(raw, billable.CacheCreationTokens)
	return billable
}

// scaleOpenAICacheCreationTTLBreakdown 按与 5m/1h 相同的口径换算 OpenAI 的
// 30m/12h 缓存写入明细：保持原始比例，且两者之和等于换算后的 CacheCreationTokens，
// 使 openAICacheCreationTTLCost 的"互斥且穷尽"校验在 billable 口径下依然成立。
// 原始明细无效（负数、超出聚合值或聚合值缺失）时返回 0/0，计费回退到聚合单价，
// 与 raw 口径下 openAICacheCreationTTLCost 的回退行为一致。
func scaleOpenAICacheCreationTTLBreakdown(raw UsageTokens, billableAggregate int) (int, int) {
	raw30m, raw12h := raw.CacheCreation30mTokens, raw.CacheCreation12hTokens
	detailTotal := raw30m + raw12h
	if raw30m < 0 || raw12h < 0 || detailTotal <= 0 || raw.CacheCreationTokens <= 0 || detailTotal > raw.CacheCreationTokens {
		return 0, 0
	}
	billableDetailTotal := billableAggregate
	if detailTotal < raw.CacheCreationTokens {
		// 明细未覆盖整个聚合值（上游部分上报）：按明细占比缩放，不超过聚合值。
		billableDetailTotal = int(math.Round(float64(billableAggregate) * float64(detailTotal) / float64(raw.CacheCreationTokens)))
		if billableDetailTotal > billableAggregate {
			billableDetailTotal = billableAggregate
		}
	}
	billable30m := int(math.Round(float64(billableDetailTotal) * float64(raw30m) / float64(detailTotal)))
	if billable30m < 0 {
		billable30m = 0
	}
	if billable30m > billableDetailTotal {
		billable30m = billableDetailTotal
	}
	return billable30m, billableDetailTotal - billable30m
}

func normalizeTokenMultiplier(multiplier float64) float64 {
	switch {
	case math.IsNaN(multiplier), multiplier <= 0:
		return 0
	case math.IsInf(multiplier, 1), multiplier > maxTokenMultiplier:
		return maxTokenMultiplier
	default:
		return multiplier
	}
}

func roundedTokenCount(raw int, multiplier float64) int {
	if raw <= 0 || multiplier <= 0 || math.IsNaN(multiplier) {
		return 0
	}
	value := math.Round(float64(raw) * normalizeTokenMultiplier(multiplier))
	maxInt := int(^uint(0) >> 1)
	if value >= float64(maxInt) {
		return maxInt
	}
	return int(value)
}

func nonNegativeTokenCount(raw int) int {
	if raw < 0 {
		return 0
	}
	return raw
}

// scaleCacheCreationBreakdown preserves the 5m/1h ratio while making the
// rounded detail total consistent with the rounded aggregate token bucket.
func scaleCacheCreationBreakdown(raw UsageTokens, billableAggregate int, multiplier float64) (int, int) {
	raw5m, raw1h := normalizeCacheCreationBreakdown(raw)
	detailTotal := raw5m + raw1h
	if detailTotal <= 0 {
		return 0, 0
	}
	billableDetailTotal := roundedTokenCount(detailTotal, multiplier)
	if raw.CacheCreationTokens > 0 && billableDetailTotal > billableAggregate {
		billableDetailTotal = billableAggregate
	}
	billable5m := int(math.Round(float64(billableDetailTotal) * float64(raw5m) / float64(detailTotal)))
	if billable5m < 0 {
		billable5m = 0
	}
	if billable5m > billableDetailTotal {
		billable5m = billableDetailTotal
	}
	return billable5m, billableDetailTotal - billable5m
}

func snapshotTokenCount(value int) *int {
	value = nonNegativeTokenCount(value)
	return &value
}

func snapshotTokenMultiplier(value float64) *float64 {
	value = normalizeTokenMultiplier(value)
	return &value
}

// applyBillableTokenSnapshot attaches both billable counts and the exact
// multiplier policy to a newly-created usage log.
func applyBillableTokenSnapshot(log *UsageLog, billable UsageTokens, multipliers TokenMultipliers) {
	if log == nil {
		return
	}
	log.BillableInputTokens = snapshotTokenCount(billable.InputTokens)
	log.BillableOutputTokens = snapshotTokenCount(billable.OutputTokens)
	log.BillableCacheCreationTokens = snapshotTokenCount(billable.CacheCreationTokens)
	log.BillableCacheReadTokens = snapshotTokenCount(billable.CacheReadTokens)
	log.InputTokenMultiplier = snapshotTokenMultiplier(multipliers.Input)
	log.OutputTokenMultiplier = snapshotTokenMultiplier(multipliers.Output)
	log.CacheCreationTokenMultiplier = snapshotTokenMultiplier(multipliers.CacheCreation)
	log.CacheReadTokenMultiplier = snapshotTokenMultiplier(multipliers.CacheRead)
}

// useBillableActualCost keeps upstream/raw accounting on rawCost while using
// billableCost only for the customer charge.
func useBillableActualCost(rawCost, billableCost *CostBreakdown) *CostBreakdown {
	if rawCost == nil {
		return billableCost
	}
	if billableCost != nil {
		rawCost.ActualCost = billableCost.ActualCost
		rawCost.LongContextBillingApplied = billableCost.LongContextBillingApplied
	}
	return rawCost
}
