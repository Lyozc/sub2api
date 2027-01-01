package service

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/tidwall/gjson"
)

// KlingRequestUsage is determined before forwarding a paid creation request.
// The same values drive the reservation and the accepted-task usage receipt.
type KlingRequestUsage struct {
	BillingModel    string
	ImageCount      int
	VideoCount      int
	ImageInputSize  string
	VideoSeconds    int
	VideoResolution string
}

func PrepareKlingUsage(ctx context.Context, endpoint KlingEndpoint, model string, body []byte) (KlingRequestUsage, error) {
	usage := KlingRequestUsage{BillingModel: KlingBillingModel(model, body)}
	// Kling 4.5 has no std/pro mode and video2api refuses "pro" for it.
	// Refuse it here too, before any balance is reserved.
	if IsKling45Model(model) && KlingRequestMode(body) == "pro" {
		return usage, errors.New("kling-v4-5-preview has no std/pro mode; omit mode or send std")
	}
	if IsKlingDraftEndpoint(endpoint) {
		if _, _, err := KlingDraftSourceTaskID(body); err != nil {
			return usage, err
		}
		// Kling bills the final video at the 1080p rate for the draft's
		// duration. The handler reads that duration from the source task.
		usage.BillingModel = KlingModel45
		usage.VideoCount = 1
		usage.VideoResolution = VideoBillingResolution1080P
		return usage, nil
	}
	if endpoint == KlingEndpointImage4Generation {
		settings := gjson.GetBytes(body, "settings")
		size := settings.Get("resolution").String()
		if size == "" {
			size = "2k"
		}
		usage.ImageCount = 1
		count := settings.Get("n")
		if settings.Get("result_type").String() == "series" {
			usage.ImageCount = 4
			count = settings.Get("series_amount")
		}
		if count.Exists() {
			n, ok := positiveKlingDuration(count)
			if !ok || n < 1 || n > 9 {
				return usage, errors.New("image output count must be a whole number from 1 to 9")
			}
			usage.ImageCount = n
		}
		usage.ImageInputSize = strings.ToUpper(size)
		usage.BillingModel = klingImage4BillingModel(usage.ImageInputSize)
		return usage, nil
	}
	if endpoint == KlingEndpointImagesGeneration || endpoint == KlingEndpointImageEdit {
		usage.ImageCount = 1
		if n, other := gjson.GetBytes(body, "n"), gjson.GetBytes(body, "image_count"); n.Exists() && other.Exists() && n.Int() != other.Int() {
			return usage, errors.New("n and image_count conflict")
		}
		for _, name := range []string{"image_count", "n"} {
			n := gjson.GetBytes(body, name)
			if n.Exists() {
				if n.Type != gjson.Number || n.Float() != float64(n.Int()) || n.Int() < 1 || n.Int() > 9 {
					return usage, errors.New("image count must be an integer between 1 and 9")
				}
				usage.ImageCount = int(n.Int())
			}
		}
		size := gjson.GetBytes(body, "resolution").String()
		if size == "" {
			size = gjson.GetBytes(body, "size").String()
		}
		usage.ImageInputSize = strings.ToUpper(size)
		switch strings.ToLower(model) {
		case "kling-image-v4_0", "kling-image-v4", "kolors-v4":
			if size == "" {
				usage.ImageInputSize = "2K"
			}
			usage.BillingModel = klingImage4BillingModel(usage.ImageInputSize)
		default:
			if size == "" {
				usage.ImageInputSize = "1K"
			}
		}
		return usage, nil
	}
	var countPath string
	switch endpoint {
	case KlingEndpointText2Video, KlingEndpointImage2Video, KlingEndpointMotion:
		countPath = "video_count"
	default:
		countPath = "settings.n"
	}
	usage.VideoCount = 1
	if n := gjson.GetBytes(body, countPath); n.Exists() {
		if n.Type != gjson.Number || n.Float() != float64(n.Int()) || n.Int() < 1 || n.Int() > 4 || endpoint == KlingEndpointMotion && n.Int() != 1 {
			return usage, errors.New("invalid video output count for this endpoint")
		}
		usage.VideoCount = int(n.Int())
	}
	usage.VideoResolution = KlingRequestResolution(body)
	if usage.VideoResolution == "" {
		usage.VideoResolution = klingDefaultResolution(endpoint, model, body)
	}
	if endpoint == KlingEndpointMotion {
		orientation := gjson.GetBytes(body, "character_orientation").String()
		if orientation != "image" && orientation != "video" {
			return usage, errors.New("motion control requires character_orientation image or video")
		}
		image := gjson.GetBytes(body, "image_url").String()
		if strings.HasPrefix(image, "data:image/") {
			if err := validateVideoFrame(image, VideoStudioCapabilities(model)["motion"], "motion image"); err != nil {
				return usage, err
			}
		} else if err := ValidateVideoReferenceURL(image); err != nil {
			return usage, errors.New("motion control requires a public image_url or an uploaded image")
		}
		var duration float64
		if gjson.GetBytes(body, "motion_id").Exists() {
			ms, _ := ctx.Value(klingMotionMS{}).(int64)
			if ms <= 0 || gjson.GetBytes(body, "video_url").Exists() {
				return usage, errors.New("motion_id requires verified library metadata and no video_url")
			}
			duration = float64(ms) / 1000
		} else {
			var err error
			duration, err = klingReferenceProbe(ctx, gjson.GetBytes(body, "video_url").String())
			if err != nil {
				return usage, err
			}
		}
		if duration < 3 || duration > 30.5 || orientation == "image" && duration > 10 {
			return usage, errors.New("motion source duration outside orientation limits")
		}
		usage.VideoSeconds = int(math.Ceil(duration))
		if usage.VideoResolution == "" {
			usage.VideoResolution = "720p"
		}
		return usage, nil
	}
	usage.VideoSeconds = KlingRequestDurationSeconds(body)
	flash := endpoint == KlingEndpointFlashText || endpoint == KlingEndpointFlashImage || endpoint == KlingEndpointFlashOmni
	omni := endpoint == KlingEndpointKling4Omni || endpoint == KlingEndpointFlashOmni
	if omni || flash {
		if !gjson.GetBytes(body, "settings.duration").Exists() {
			usage.VideoSeconds = 10
		}
		if usage.VideoResolution == "" {
			if flash {
				usage.VideoResolution = "720p"
			} else {
				usage.VideoResolution = "1080p"
			}
		}
	}
	referenceSeconds, err := sumKlingReferenceSeconds(ctx, body, omni)
	if err != nil {
		return usage, err
	}
	usage.VideoSeconds += referenceSeconds
	return usage, nil
}

const klingImage8KModel = "kling-image-v4_0-8k"

// Keep the pre-8K pricing fallback for existing Kling groups, without changing
// the actual size on the receipt or the pricing of other providers.
func klingImage8KPriceTier(key *APIKey, resolved *ResolvedPricing) string {
	if apiKeyHasConfiguredImagePrice(key, ImageBillingSize8K) {
		return ImageBillingSize8K
	}
	if resolved != nil {
		for _, tier := range resolved.RequestTiers {
			if tier.TierLabel == ImageBillingSize8K && tier.PerRequestPrice != nil {
				return ImageBillingSize8K
			}
		}
	}
	return ImageBillingSize4K
}

// Require an administrator-supplied price before accepting a paid 8K request.
func (s *OpenAIGatewayService) Kling8KPriceConfigured(ctx context.Context, key *APIKey) bool {
	if key == nil || key.Group == nil {
		return false
	}
	if key.Group.ImagePrice8K != nil || key.Group.ImagePrice4K != nil {
		return true
	}
	resolved := s.resolveOpenAIChannelPricing(ctx, klingImage8KModel, key)
	if resolved == nil || (resolved.Mode != BillingModeImage && resolved.Mode != BillingModePerRequest) {
		return false
	}
	if resolved.channelPricing != nil && resolved.channelPricing.PerRequestPrice != nil {
		return true
	}
	for _, tier := range resolved.RequestTiers {
		if (tier.TierLabel == ImageBillingSize8K || tier.TierLabel == ImageBillingSize4K) && tier.PerRequestPrice != nil {
			return true
		}
	}
	return false
}

// KlingVideoBillingModel returns the billing model of a video request. A pro
// request keeps a separate price family when the capability catalog declares
// a pro mode, or when the caller's group or channel prices that family.
// Otherwise it bills at the model's standard price. Kling 4.5 has no pro
// family.
func (s *OpenAIGatewayService) KlingVideoBillingModel(ctx context.Context, key *APIKey, model string, body []byte) string {
	billing := KlingBillingModel(model, body)
	model = strings.TrimSpace(model)
	if billing != model || IsKling45Model(model) || KlingRequestMode(body) != "pro" {
		return billing
	}
	if pro := model + "-pro"; s.klingVideoFamilyPriced(ctx, key, pro) {
		return pro
	}
	return billing
}

// klingVideoFamilyPriced reports whether the key's group prices model at any
// resolution, or a group or channel pricing rule exists for it.
func (s *OpenAIGatewayService) klingVideoFamilyPriced(ctx context.Context, key *APIKey, model string) bool {
	if s == nil || key == nil || key.Group == nil {
		return false
	}
	key = s.apiKeyWithFreshGroupMediaPricing(ctx, key)
	if len(NormalizeVideoModelPrices(key.Group.VideoModelPrices)[CanonicalVideoPriceFamily(model)]) > 0 {
		return true
	}
	return klingRulePricesVideo(s.resolveOpenAIChannelPricing(ctx, model, key), "")
}

// KlingVideoPriceConfigured reports whether an administrator priced this
// Kling video tier. It checks the sources in the order calculateOpenAIVideoCost
// bills them: a group pricing rule in video mode, the group's model or flat
// video prices, then a channel pricing rule. Unpriced tiers are refused before
// forwarding instead of being billed at the generic default video price.
// Simple mode records usage without billing it, so it refuses nothing.
func (s *OpenAIGatewayService) KlingVideoPriceConfigured(ctx context.Context, key *APIKey, billingModel, resolution string) bool {
	if s != nil && s.cfg != nil && s.cfg.RunMode == config.RunModeSimple && !simpleModeKeyRateLimitBillingEnabled(s.cfg, key) {
		return true
	}
	if key == nil || key.Group == nil {
		return false
	}
	resolution = NormalizeVideoBillingResolutionOrDefault(resolution)
	var resolved *ResolvedPricing
	if s != nil {
		resolved = s.resolveOpenAIChannelPricing(ctx, billingModel, key)
	}
	// A group rule in video mode bills first, even for a tier it leaves unpriced.
	if resolved != nil && resolved.Source == PricingSourceGroup && resolved.Mode == BillingModeVideo {
		return klingRulePricesVideo(resolved, resolution)
	}
	if billed, priced := klingGroupVideoPrice(key, billingModel, resolution); billed {
		return priced
	}
	if s == nil {
		return false
	}
	if fresh := s.apiKeyWithFreshGroupMediaPricing(ctx, key); fresh != key {
		if billed, priced := klingGroupVideoPrice(fresh, billingModel, resolution); billed {
			return priced
		}
	}
	return klingRulePricesVideo(resolved, resolution)
}

// klingGroupVideoPrice mirrors calculateOpenAIVideoCost for the group's own
// prices. Billing uses them whenever apiKeyHasConfiguredVideoPrice finds one,
// and getVideoUnitPrice then reads the model price for the tier or the flat
// 480p, 720p or 1080p price. For other tiers, such as 4k, the flat lookup
// returns the 480p column, which getVideoUnitPrice ignores: billing then
// charges the default price, so only a model price covers those tiers.
func klingGroupVideoPrice(key *APIKey, model, resolution string) (billed, priced bool) {
	if !apiKeyHasConfiguredVideoPrice(key, model, resolution) {
		return false, false
	}
	if LookupVideoModelPrice(key.Group.VideoModelPrices, model, resolution) != nil {
		return true, true
	}
	switch resolution {
	case VideoBillingResolution480P, VideoBillingResolution720P, VideoBillingResolution1080P:
		return true, true
	default:
		return true, false
	}
}

// klingRulePricesVideo mirrors calculateOpenAIVideoCost: a group rule prices
// video in video mode, a channel rule in per-request, image or video mode.
// With a tier, the rule must also price that resolution or set a default.
func klingRulePricesVideo(resolved *ResolvedPricing, tier string) bool {
	if resolved == nil {
		return false
	}
	switch resolved.Source {
	case PricingSourceGroup:
		if resolved.Mode != BillingModeVideo {
			return false
		}
	case PricingSourceChannel:
		if resolved.Mode != BillingModePerRequest && resolved.Mode != BillingModeImage && resolved.Mode != BillingModeVideo {
			return false
		}
	default:
		return false
	}
	if tier == "" || resolved.channelPricing != nil && resolved.channelPricing.PerRequestPrice != nil {
		return true
	}
	for _, interval := range resolved.RequestTiers {
		if interval.TierLabel == tier && interval.PerRequestPrice != nil {
			return true
		}
	}
	return false
}

// Count configured accounts, including temporarily unschedulable ones, so a
// cooldown cannot silently change which relay owns the caller's element library.
func (s *OpenAIGatewayService) SingleKlingElementRelay(ctx context.Context, groupID *int64) (int64, error) {
	if groupID == nil || *groupID <= 0 {
		return 0, errors.New("a group with one configured Kling relay is required for Kling elements")
	}
	accounts, err := s.accountRepo.ListByGroup(ctx, *groupID)
	if err != nil {
		return 0, err
	}
	var id int64
	for _, account := range accounts {
		if account.IsKling() {
			if id != 0 {
				return 0, errors.New("exactly one Kling relay must be configured in this group for Kling elements")
			}
			id = account.ID
		}
	}
	if id == 0 {
		return 0, ErrNoAvailableAccounts
	}
	return id, nil
}

func klingImage4BillingModel(size string) string {
	if size == "8K" {
		return klingImage8KModel
	}
	return "kling-image-v4_0"
}
