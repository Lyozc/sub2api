package service

import (
	"context"
	"errors"
	"math"
	"strings"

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
	if endpoint == KlingEndpointImagesGeneration {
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
		switch VideoCapabilityModelID(model) {
		case "kling-video-v4-5-preview":
			usage.VideoResolution = VideoBillingResolution480P
		case "kling-video-v3-0-turbo":
			usage.VideoResolution = VideoBillingResolution720P
		}
	}
	if endpoint == KlingEndpointMotion {
		orientation := gjson.GetBytes(body, "character_orientation").String()
		if orientation != "image" && orientation != "video" {
			return usage, errors.New("motion control requires character_orientation image or video")
		}
		if err := ValidateVideoReferenceURL(gjson.GetBytes(body, "image_url").String()); err != nil {
			return usage, errors.New("motion control requires a public image_url")
		}
		duration, err := klingReferenceProbe(ctx, gjson.GetBytes(body, "video_url").String())
		if err != nil {
			return usage, err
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
