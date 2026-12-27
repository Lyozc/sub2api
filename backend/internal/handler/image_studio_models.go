package handler

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

func resolveImageStudioUnitPrices(
	ctx context.Context,
	userID int64,
	g *service.Group,
	resolveUserMult func(context.Context, int64, int64, float64) float64,
) map[string]float64 {
	if g == nil || (g.ImagePrice1K == nil && g.ImagePrice2K == nil && g.ImagePrice4K == nil && g.ImagePrice8K == nil) {
		return nil
	}
	var mult float64
	if g.ImageRateIndependent {
		mult = g.ImageRateMultiplier
		if mult < 0 {
			mult = 0
		}
	} else {
		mult = g.RateMultiplier
		if resolveUserMult != nil {
			mult = resolveUserMult(ctx, userID, g.ID, g.RateMultiplier)
		}
		if mult <= 0 {
			mult = 1
		}
	}
	unitPrices := make(map[string]float64)
	if g.ImagePrice1K != nil && *g.ImagePrice1K >= 0 {
		unitPrices["1k"] = *g.ImagePrice1K * mult
	}
	if g.ImagePrice2K != nil && *g.ImagePrice2K >= 0 {
		unitPrices["2k"] = *g.ImagePrice2K * mult
		unitPrices["auto"] = *g.ImagePrice2K * mult
	} else if g.ImagePrice1K != nil && *g.ImagePrice1K >= 0 {
		unitPrices["auto"] = *g.ImagePrice1K * mult
	}
	if g.ImagePrice4K != nil && *g.ImagePrice4K >= 0 {
		unitPrices["4k"] = *g.ImagePrice4K * mult
	}
	if g.ImagePrice8K != nil && *g.ImagePrice8K >= 0 {
		unitPrices["8k"] = *g.ImagePrice8K * mult
	}
	if len(unitPrices) == 0 {
		return nil
	}
	return unitPrices
}

// imageStudioModelPattern 与生图工作台前端一致的生图模型识别规则。
var imageStudioModelPattern = regexp.MustCompile(`(?i)(image|dall|flux|seedream|banana|diffusion)`)

func isImageStudioModel(id, platform string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	if strings.HasPrefix(lower, "kling-") || lower == "kolors" || strings.HasPrefix(lower, "kolors-") {
		return false
	}
	return imageStudioModelPattern.MatchString(id) ||
		((platform == service.PlatformGrok || platform == service.PlatformComposite) && xai.IsGrokImagineImageModel(id))
}

// ImageStudioModels 聚合用户全部生图分组的生图模型,按分组标注返回
// (gpt/grok 生图模型同台),供前端按模型所属分组路由生成请求。
// apiKeyService 由 routes 闭包注入(浏览目录不会自动创建密钥)。
func (h *GatewayHandler) ImageStudioModels(c *gin.Context, apiKeyService *service.APIKeyService) {
	if apiKeyService == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"message": "api key service unavailable"}})
		return
	}
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"message": "User not authenticated"}})
		return
	}
	groups, err := apiKeyService.GetAvailableGroups(c.Request.Context(), subject.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": err.Error()}})
		return
	}

	entry := service.MediaEntry(groups, service.MediaImage)
	sources := mediaSourcesForKind(groups, service.MediaImage)
	if len(sources) == 0 {
		c.JSON(403, gin.H{"error": gin.H{"code": "MEDIA_GROUP_ACCESS", "message": service.ErrImageStudioNoImageGroup.Error()}})
		return
	}
	models := h.imageCatalog(c.Request.Context(), sources, subject.UserID, entry != nil)
	if entry != nil {
		models = filterEntryModels(models, entry)
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": models})
}

func (h *GatewayHandler) imageCatalog(ctx context.Context, groups []service.Group, userID int64, unified bool) []mediaModel {
	if unified {
		groups = service.UnifiedMediaSources(groups, service.MediaImage)
	}
	requested, _ := ctx.Value(requestedMediaModelKey{}).(string)
	out := make([]mediaModel, 0)
	seen := map[string]bool{}
	var resolveMult func(context.Context, int64, int64, float64) float64
	if h.gatewayService != nil {
		resolveMult = h.gatewayService.ResolveUserGroupRateMultiplier
	}
	for i := range groups {
		if !unified {
			seen = map[string]bool{}
		}
		g := &groups[i]
		if requested != "" && seen[requested] {
			break
		}
		if g.Platform == service.PlatformKling {
			if unified {
				for _, item := range h.klingImageCatalog(ctx, g, userID) {
					if !seen[item.ID] {
						out = append(out, item)
						seen[item.ID] = true
					}
				}
			}
			continue
		}
		unitPrices := resolveImageStudioUnitPrices(ctx, userID, g, resolveMult)
		mult := g.ImageRateMultiplier
		if !g.ImageRateIndependent {
			mult = g.RateMultiplier
			if resolveMult != nil {
				mult = resolveMult(ctx, userID, g.ID, g.RateMultiplier)
			}
		}
		ids := h.studioAvailableModels(ctx, g)
		if g.ModelAllowlistEnabled() {
			ids = g.ModelAllowlist.FilterForListing(ids)
		}
		for _, id := range ids {
			id = strings.TrimSpace(id)
			if id == "" || requested != "" && id != requested || seen[id] || !isImageStudioModel(id, g.Platform) {
				continue
			}
			if unified {
				if g.Platform == service.PlatformMuse && !service.IsMuseModel(id) {
					continue
				}
				var priced bool
				unitPrices, priced = h.openAIGatewayService.StudioImageQuote(ctx, g, id, mult)
				if !priced {
					continue
				}
			}
			seen[id] = true
			out = append(out, mediaModel{ID: id, GroupID: g.ID, GroupName: g.Name, Platform: string(g.Platform), UnitPrices: unitPrices})
		}
	}
	return out
}

func (h *GatewayHandler) klingImageCatalog(ctx context.Context, g *service.Group, userID int64) []mediaModel {
	pricing := *g
	pricing.RateMultiplier = h.gatewayService.ResolveUserGroupRateMultiplier(ctx, userID, g.ID, g.RateMultiplier)
	mult := pricing.RateMultiplier
	if g.ImageRateIndependent {
		mult = g.ImageRateMultiplier
	}
	requested, _ := ctx.Value(requestedMediaModelKey{}).(string)
	var items []mediaModel
	add := func(id, provider string, caps *service.StudioImageCapabilities) {
		if caps == nil || requested != "" && id != requested || !g.ModelAllowlist.Allows(id) {
			return
		}
		prices := make(map[string]float64)
		var allowed []string
		for _, r := range caps.Resolutions {
			tier := strings.ToUpper(r)
			if provider == "dreamina" {
				tier = service.DreaminaImageBillingTier(r)
			}
			unit := g.GetImagePrice(tier)
			if !service.MediaPriceConfigured(unit) {
				continue
			}
			prices[r] = *unit * max(0, mult)
			allowed = append(allowed, r)
		}
		if len(allowed) == 0 {
			return
		}
		caps.Resolutions = allowed
		if !slices.Contains(allowed, caps.DefaultResolution) {
			caps.DefaultResolution = allowed[0]
		}
		prices["auto"] = prices[caps.DefaultResolution]
		items = append(items, mediaModel{ID: id, GroupID: g.ID, GroupName: g.Name, Platform: g.Platform, Provider: provider, UnitPrices: prices, ImageCapabilities: caps})
	}
	for _, id := range h.gatewayService.KlingCatalog(ctx, g.ID, service.MediaImage) {
		add(id, service.PlatformKling, service.KlingImageCapabilities(id))
	}
	if h.openAIGatewayService != nil && (requested == "" || len(items) == 0 && !strings.HasPrefix(requested, "gpt-image-") && !strings.HasPrefix(requested, "grok-") && !strings.HasPrefix(requested, "nano-banana")) {
		discovery, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		relay, err := h.openAIGatewayService.DreaminaRelayAccount(discovery, g.ID)
		if err == nil {
			models, _ := h.openAIGatewayService.DreaminaModels(discovery, relay, "image")
			for _, model := range models {
				if model.ID != "" {
					add(model.ID, "dreamina", model.ImageStudioCapabilities())
				}
			}
		}
	}
	return items
}
