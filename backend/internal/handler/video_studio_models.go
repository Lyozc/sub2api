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

// videoStudioModelPattern 与视频工作台前端一致的视频模型识别规则。
var videoStudioModelPattern = regexp.MustCompile(`(?i)(video|imagine|seedance|veo|sora|kling)`)

func isVideoStudioModel(id, platform string) bool {
	if platform == service.PlatformKling {
		return service.IsKlingVideoModel(id)
	}
	if platform == service.PlatformFlow {
		return service.IsFlowModel(id)
	}
	lower := strings.ToLower(id)
	isGrokImage := (platform == service.PlatformGrok || platform == service.PlatformComposite) && xai.IsGrokImagineImageModel(id)
	return videoStudioModelPattern.MatchString(id) && !strings.Contains(lower, "image") && !isGrokImage
}

// VideoStudioModels 聚合用户全部视频分组的视频模型,按分组标注返回
// (多个 grok/composite 视频分组同台),供前端按模型所属分组路由生成请求。
// apiKeyService 由 routes 闭包注入(浏览目录不会自动创建密钥)。
func (h *GatewayHandler) VideoStudioModels(c *gin.Context, apiKeyService *service.APIKeyService, dreamina *OpenAIGatewayHandler) {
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

	if len(mediaSourcesForKind(groups, service.MediaVideo)) == 0 {
		c.JSON(403, gin.H{"error": gin.H{"code": "MEDIA_GROUP_ACCESS", "message": "No accessible video group"}})
		return
	}
	h.listVideoModels(c, groups, subject.UserID, dreamina, false)
}

// VideoAPIModels is scoped to the caller's key, never the other studio groups.
func (h *GatewayHandler) VideoAPIModels(c *gin.Context, dreamina *OpenAIGatewayHandler) {
	key, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || key == nil || key.Group == nil || !key.Group.AllowImageGeneration {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"message": "A media-enabled group is required"}})
		return
	}
	switch key.Group.Platform {
	case service.PlatformKling, service.PlatformMuse, service.PlatformGrok, service.PlatformFlow:
		h.listVideoModels(c, []service.Group{*key.Group}, key.UserID, dreamina, true)
	default:
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"message": "Video catalog not available for this platform"}})
	}
}

func (h *GatewayHandler) listVideoModels(c *gin.Context, groups []service.Group, userID int64, dreamina *OpenAIGatewayHandler, public bool) {
	var gateway *service.OpenAIGatewayService
	if dreamina != nil {
		gateway = dreamina.gatewayService
	}
	entry := service.MediaEntry(groups, service.MediaVideo)
	out := h.buildVideoCatalog(c.Request.Context(), mediaSourcesForKind(groups, service.MediaVideo), userID, gateway, entry != nil)
	if entry != nil {
		out = filterEntryModels(out, entry)
	}
	if public {
		items := make([]gin.H, 0, len(out))
		for _, item := range out {
			provider := item.Provider
			if provider == "" {
				provider = item.Platform
			}
			items = append(items, gin.H{"id": item.ID, "provider": provider, "capabilities": item.Capabilities})
		}
		c.JSON(http.StatusOK, gin.H{"object": "list", "data": items})
		return
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": out})
}

type mediaModel struct {
	ImageCapabilities *service.StudioImageCapabilities     `json:"image_capabilities,omitempty"`
	ID                string                               `json:"id"`
	GroupID           int64                                `json:"group_id"`
	GroupName         string                               `json:"group_name"`
	Platform          string                               `json:"platform"`
	Provider          string                               `json:"provider,omitempty"`
	Capabilities      map[string]service.VideoCapabilities `json:"capabilities,omitempty"`
	UnitPrices        map[string]float64                   `json:"unit_prices,omitempty"`
	ProUnitPrices     map[string]float64                   `json:"pro_unit_prices,omitempty"`
}

func (h *GatewayHandler) videoCatalog(ctx context.Context, groups []service.Group, userID int64, gateway *service.OpenAIGatewayService) []mediaModel {
	return h.buildVideoCatalog(ctx, groups, userID, gateway, true)
}

func (h *GatewayHandler) buildVideoCatalog(ctx context.Context, groups []service.Group, userID int64, gateway *service.OpenAIGatewayService, unified bool) []mediaModel {
	if unified {
		groups = service.UnifiedMediaSources(groups, service.MediaVideo)
	}
	requested, _ := ctx.Value(requestedMediaModelKey{}).(string)
	out := make([]mediaModel, 0)
	seen := map[string]bool{}
	for i := range groups {
		g := &groups[i]
		pricingGroup := *g
		if !g.VideoRateIndependent {
			pricingGroup.RateMultiplier = h.gatewayService.ResolveUserGroupRateMultiplier(ctx, userID, g.ID, g.RateMultiplier)
		}
		var ids []string
		if unified && g.Platform == service.PlatformKling {
			ids = h.gatewayService.KlingCatalog(ctx, g.ID, service.MediaVideo)
		} else {
			ids = h.studioAvailableModels(ctx, g)
		}
		if g.ModelAllowlistEnabled() {
			ids = g.ModelAllowlist.FilterForListing(ids)
		}
		var live map[string]service.KlingModel
		if g.Platform == service.PlatformKling && gateway != nil && requested == "" {
			if models, err := gateway.KlingGroupModels(ctx, g.ID); err == nil {
				live = map[string]service.KlingModel{}
				for _, model := range models {
					live[model.ID] = model
				}
			}
		}
		for _, id := range ids {
			id = strings.TrimSpace(id)
			if id == "" || requested != "" && id != requested || seen[id] || !isVideoStudioModel(id, g.Platform) {
				continue
			}
			if g.Platform == service.PlatformFlow {
				caps := service.FlowCapabilities(id)
				if !g.ModelAllowlist.Allows(id+"-extend") || !slices.Contains(ids, id+"-extend") {
					delete(caps, "extend")
				}
				prices := service.FlowPrices(id, &pricingGroup)
				caps = pricedVideoModes(caps, prices, nil)
				if len(caps) == 0 {
					continue
				}
				seen[id] = true
				out = append(out, mediaModel{ID: id, GroupID: g.ID, GroupName: g.Name, Platform: g.Platform, Provider: g.Platform, Capabilities: caps, UnitPrices: prices})
				continue
			}
			var proPrices map[string]float64
			if g.Platform == service.PlatformKling || service.IsKlingVideoModel(id) {
				proPrices = service.VideoStudioUnitPrices(id+"-pro", &pricingGroup)
			}
			caps := service.VideoStudioCapabilities(id)
			if live != nil {
				m, exists := live[id]
				if !exists {
					continue
				}
				caps = m.VideoModes(caps)
			}
			prices := service.VideoStudioUnitPrices(id, &pricingGroup)
			if unified {
				if service.IsFlowModel(id) || g.Platform == service.PlatformMuse && !service.IsMuseModel(id) {
					continue
				}
				caps = pricedVideoModes(caps, prices, proPrices)
				if len(caps) == 0 {
					continue
				}
			}
			seen[id] = true
			out = append(out, mediaModel{ID: id, GroupID: g.ID, GroupName: g.Name, Platform: g.Platform, Capabilities: caps, UnitPrices: prices, ProUnitPrices: proPrices})
		}
	}
	if gateway != nil && (requested == "" || !seen[requested]) {
		for i := range groups {
			g := &groups[i]
			if g.Platform != service.PlatformKling {
				continue
			}
			models := h.dreaminaVideos(ctx, g.ID, gateway)
			pricingGroup := *g
			pricingGroup.RateMultiplier = h.gatewayService.ResolveUserGroupRateMultiplier(ctx, userID, g.ID, g.RateMultiplier)
			for _, model := range models {
				if model.ID == "" || requested != "" && model.ID != requested || seen[model.ID] || !g.ModelAllowlist.Allows(model.ID) {
					continue
				}
				prices := service.DreaminaVideoStudioUnitPrices(model.ID, &pricingGroup)
				capabilities := pricedVideoModes(model.VideoStudioCapabilities(), prices, nil)
				if len(capabilities) == 0 {
					continue
				}
				seen[model.ID] = true
				out = append(out, mediaModel{ID: model.ID, GroupID: g.ID, GroupName: g.Name, Platform: g.Platform, Provider: "dreamina", Capabilities: capabilities, UnitPrices: prices})
			}
		}
	}

	return out
}

func (h *GatewayHandler) dreaminaVideos(ctx context.Context, groupID int64, gateway *service.OpenAIGatewayService) []service.DreaminaModel {
	if gateway == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	account, err := gateway.DreaminaRelayAccount(ctx, groupID)
	if err != nil {
		return nil
	}
	models, _ := gateway.DreaminaModels(ctx, account, "video")
	return models
}

// Never modify the shared capability catalog. Only expose modes with an
// executable duration and a quoted resolution, including explicit free rates
// resulting from a user-specific multiplier.
func pricedVideoModes(modes map[string]service.VideoCapabilities, prices, pro map[string]float64) map[string]service.VideoCapabilities {
	out := make(map[string]service.VideoCapabilities, len(modes))
	for name, mode := range modes {
		var allowed []string
		for _, res := range mode.Resolutions {
			if res == "" {
				continue
			}
			if _, ok := prices[res]; ok {
				allowed = append(allowed, res)
			}
		}
		if len(allowed) == 0 || len(mode.Durations) == 0 {
			continue
		}
		mode.Resolutions = allowed
		if !slices.Contains(allowed, mode.DefaultResolution) {
			mode.DefaultResolution = allowed[0]
		}
		if len(pro) == 0 && slices.Contains(mode.Modes, "pro") {
			mode.Modes = slices.DeleteFunc(slices.Clone(mode.Modes), func(m string) bool { return m == "pro" })
		}
		out[name] = mode
	}
	return out
}
