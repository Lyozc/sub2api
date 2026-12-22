package handler

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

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
// apiKeyService 由 routes 闭包注入(每分组一把工作台密钥已在 relay 中确保)。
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
	groups, err := apiKeyService.ImageStudioGroups(c.Request.Context(), subject.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": err.Error()}})
		return
	}

	type modelItem struct {
		ID         string             `json:"id"`
		GroupID    int64              `json:"group_id"`
		GroupName  string             `json:"group_name"`
		Platform   string             `json:"platform"`
		UnitPrices map[string]float64 `json:"unit_prices,omitempty"`
	}
	out := make([]modelItem, 0)
	seen := map[string]bool{}
	var resolveMult func(context.Context, int64, int64, float64) float64
	if h.gatewayService != nil {
		resolveMult = h.gatewayService.ResolveUserGroupRateMultiplier
	}
	for i := range groups {
		g := &groups[i]
		unitPrices := resolveImageStudioUnitPrices(c.Request.Context(), subject.UserID, g, resolveMult)
		ids := h.studioAvailableModels(c.Request.Context(), g)
		if g.ModelAllowlistEnabled() {
			ids = g.ModelAllowlist.FilterForListing(ids)
		}
		for _, id := range ids {
			id = strings.TrimSpace(id)
			key := fmt.Sprintf("%d:%s", g.ID, id)
			if id == "" || seen[key] || !isImageStudioModel(id, g.Platform) {
				continue
			}
			seen[key] = true
			out = append(out, modelItem{ID: id, GroupID: g.ID, GroupName: g.Name, Platform: string(g.Platform), UnitPrices: unitPrices})
		}
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": out})
}
