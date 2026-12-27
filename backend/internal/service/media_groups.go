package service

import (
	"cmp"
	"context"
	"errors"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

const (
	MediaImage = "media_image"
	MediaVideo = "media_video"
)

func IsMediaGroup(platform string) bool {
	return platform == MediaImage || platform == MediaVideo
}

// Media sources retain all access, pricing and account policies. Entry groups
// cannot themselves become a source, even if an admin toggles image access.
func MediaSource(g *Group, kind string) bool {
	if g == nil || !g.AllowImageGeneration {
		return false
	}
	switch kind {
	case MediaImage:
		return g.Platform == PlatformKling || g.Platform == PlatformOpenAI || g.Platform == PlatformGrok || g.Platform == PlatformMuse || g.Platform == PlatformComposite
	case MediaVideo:
		return g.Platform == PlatformKling || g.Platform == PlatformFlow || g.Platform == PlatformGrok || g.Platform == PlatformMuse || g.Platform == PlatformComposite
	}
	return false
}

func MediaEntry(groups []Group, kind string) *Group {
	for i := range groups {
		if groups[i].Platform == kind && IsMediaGroup(kind) {
			return &groups[i]
		}
	}
	return nil
}

func mediaAvailableGroups(groups []Group) []Group {
	image := len(UnifiedMediaSources(groups, MediaImage)) > 0
	video := len(UnifiedMediaSources(groups, MediaVideo)) > 0
	return slices.DeleteFunc(groups, func(g Group) bool {
		return (g.Platform == MediaImage && !image) || (g.Platform == MediaVideo && !video)
	})
}

func (s *APIKeyService) mediaKey(ctx context.Context, uid, gid int64) (*APIKey, error) {
	keys, _, err := s.apiKeyRepo.ListByUserID(ctx, uid, pagination.PaginationParams{Page: 1, PageSize: 1}, APIKeyListFilters{GroupID: &gid})
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, nil
	}
	if keys[0].UserID != uid || keys[0].GroupID == nil || *keys[0].GroupID != gid {
		return nil, ErrGroupNotAllowed
	}
	return &keys[0], nil
}

// EnsureMediaKey shares one credential between Studio and the public API.
// Never silently rotate a disabled key or reset its quota. Normal gateway
// authentication validates the selected credential on every request.
func (s *APIKeyService) EnsureMediaKey(ctx context.Context, uid int64, entry *Group) (*APIKey, error) {
	if entry == nil || !IsMediaGroup(entry.Platform) || !entry.IsActive() {
		return nil, ErrGroupNotAllowed
	}
	existing, err := s.mediaKey(ctx, uid, entry.ID)
	if err != nil || existing != nil {
		return existing, err
	}
	key, err := s.Create(ctx, uid, CreateAPIKeyRequest{Name: entry.Name, GroupID: &entry.ID})
	if errors.Is(err, ErrAPIKeyExists) {
		if existing, readErr := s.mediaKey(ctx, uid, entry.ID); readErr == nil && existing != nil {
			return existing, nil
		}
	}
	return key, err
}

// HasMediaKey includes disabled credentials. Their settings can be managed
// on the key page without creating a second credential.
func (s *APIKeyService) HasMediaKey(ctx context.Context, uid, gid int64) (bool, error) {
	k, err := s.mediaKey(ctx, uid, gid)
	return k != nil, err
}

var mediaTestName = regexp.MustCompile(`(?i)(测试|沙盒|试验|(?:^|[^a-z0-9])(?:tests?|testing|sandbox|staging|dev)(?:$|[^a-z0-9]))`)

func IsTestMediaSource(g *Group) bool {
	return g != nil && mediaTestName.MatchString(g.Name)
}

// An optional ordered deployment allowlist pins production sources by stable
// group ID. It can only narrow the caller's current grants. Existing tasks
// bypass this ordering and are looked up by their original owner and binding.
func UnifiedMediaSources(groups []Group, kind string) []Group {
	if !IsMediaGroup(kind) {
		return nil
	}
	raw := strings.TrimSpace(os.Getenv("SUB2API_" + strings.ToUpper(kind) + "_SOURCES"))
	order := map[int64]int{}
	for i, field := range strings.Split(raw, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(field), 10, 64); err == nil && id > 0 {
			order[id] = i
		}
	}
	out := make([]Group, 0, len(groups))
	for i := range groups {
		g := &groups[i]
		if !MediaSource(g, kind) || !g.IsActive() {
			continue
		}
		if _, ok := order[g.ID]; raw != "" && !ok || raw == "" && mediaTestName.MatchString(g.Name) {
			continue
		}
		out = append(out, *g)
	}
	slices.SortStableFunc(out, func(a, b Group) int {
		if raw != "" {
			return cmp.Compare(order[a.ID], order[b.ID])
		}
		if n := cmp.Compare(a.SortOrder, b.SortOrder); n != 0 {
			return n
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

// A configured zero tariff or a zero user multiplier is intentionally free.
// A missing, negative or non-finite rate cannot authorize a generation.
func MediaPriceConfigured(price *float64) bool {
	return price != nil && *price >= 0 && !math.IsNaN(*price) && !math.IsInf(*price, 0)
}

// StudioImageQuote resolves explicit price cards before general group prices,
// following the same precedence as calculateOpenAIImageTierCost. Token-based
// channels stay available without presenting a made-up per-image quote.
func (s *OpenAIGatewayService) StudioImageQuote(ctx context.Context, group *Group, model string, multiplier float64) (map[string]float64, bool) {
	key := &APIKey{Group: group, GroupID: &group.ID}
	var card *ResolvedPricing
	if s != nil {
		card = s.resolveOpenAIChannelPricing(ctx, model, key)
	}
	if card != nil && card.Mode == BillingModeToken && !group.ImageCountBilling {
		return nil, channelModelPricingHasExplicitRate(card.channelPricing)
	}
	rates := map[string]float64{}
	for _, tier := range []string{"1K", "2K", "4K", "8K"} {
		price := group.GetImagePrice(tier)
		if card != nil && (card.Mode == BillingModeImage || card.Mode == BillingModePerRequest) && (card.Source == PricingSourceGroup || price == nil) {
			rate := s.resolver.GetRequestTierPrice(card, tier)
			if rate == 0 {
				rate = card.DefaultPerRequestPrice
			}
			price = &rate
		}
		if price == nil {
			if unit, ok := getDefaultGrokImagineImagePrice(model, tier); ok {
				price = &unit
			}
		}
		if MediaPriceConfigured(price) {
			rates[strings.ToLower(tier)] = *price * math.Max(0, multiplier)
		}
	}
	if v, ok := rates["2k"]; ok {
		rates["auto"] = v
	} else if v, ok := rates["1k"]; ok {
		rates["auto"] = v
	}
	return rates, len(rates) > 0
}
