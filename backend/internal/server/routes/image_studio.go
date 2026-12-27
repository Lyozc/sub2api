package routes

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterImageStudioRoutes 注册生图工作台的会话直通接口(/api/v1/image-studio/*)。
//
// 用户面板使用 JWT 登录态,而 /v1/images 网关只认 API Key。本路由在 JWT 鉴权后
// 复用用户的统一生图密钥,再以该密钥身份重放网关中间件链
// (限流 → 鉴权计费 → 分组模型白名单 → 合成路由 → 分组校验),完整复用 /v1/images
// 的调度、计费与转发逻辑,用户全程无需接触密钥。
func RegisterImageStudioRoutes(
	r *gin.Engine,
	h *handler.Handlers,
	jwtAuth middleware.JWTAuthMiddleware,
	apiKeyAuth middleware.APIKeyAuthMiddleware,
	apiKeyService *service.APIKeyService,
	subscriptionService *service.SubscriptionService,
	opsService *service.OpsService,
	settingService *service.SettingService,
	compositeResolver *service.CompositeRouteResolver,
	cfg *config.Config,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	bodyLimit := middleware.RequestBodyLimit(cfg.Gateway.MaxBodySize)
	clientRequestID := middleware.ClientRequestID()
	opsErrorLogger := handler.OpsErrorLoggerMiddleware(opsService)
	endpointNorm := handler.InboundEndpointMiddleware()
	groupModelAllowlist := middleware.GroupModelAllowlist()
	rejectConflictingFields := middleware.RejectConflictingRequestFields()
	compositeTarget := compositeTargetPlatformMiddleware(compositeResolver)
	requireGroup := middleware.RequireGroupAssignment(settingService, middleware.OpenAIErrorWriter)
	billableUsageResponse := middleware.BillableUsageResponse()

	deliveries := new(handler.ImageStudioDeliveries)
	imagesTarget := func(c *gin.Context) {
		switch getGroupPlatform(c) {
		case service.PlatformKling:
			h.OpenAIGateway.UnifiedKlingImage(c)
		case service.PlatformOpenAI:
			h.OpenAIGateway.Images(c)
		case service.PlatformGrok, service.PlatformMuse:
			h.OpenAIGateway.GrokImages(c)
		default:
			service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalFeatureGate)
			c.JSON(http.StatusNotFound, gin.H{
				"error": gin.H{
					"type":    "not_found_error",
					"message": "Images API is not supported for this platform",
				},
			})
		}
	}

	// relay 把面板请求伪装成对应网关端点后按网关顺序注册中间件链。
	// canonicalPath 同时用于 handler 内部的 endpoint 归一化(使用记录归类),
	// 请求结束后恢复原始路径,避免影响 gin 的路由匹配上下文。
	// 缓冲 writer 装在 BillableUsageResponse 之外:grok 生图响应的 imgen.x.ai
	// 图片 URL 会被内联下载并改写为 b64_json,前端无需再访问该 CDN。
	relay := func(canonicalPath string, target gin.HandlerFunc) []gin.HandlerFunc {
		prepare := func(c *gin.Context) {
			subject, ok := middleware.GetAuthSubjectFromContext(c)
			if !ok {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "User not authenticated"})
				return
			}
			apiKey, err := studioMediaKey(c, apiKeyService, subject.UserID, service.MediaImage, c.GetHeader("X-Image-Studio-Group"), false, h.Gateway.ResolveMediaGroup)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"message": err.Error()})
				return
			}

			origPath := c.Request.URL.Path
			c.Request.URL.Path = canonicalPath
			defer func() { c.Request.URL.Path = origPath }()
			c.Request.Header.Set("Authorization", "Bearer "+apiKey.Key)
			c.Next()
		}
		if canonicalPath == "/v1/images/generations/:request_id" {
			return []gin.HandlerFunc{prepare, bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), billableUsageResponse, groupModelAllowlist, rejectConflictingFields, requireGroup, func(c *gin.Context) {
				if !middleware.IsResolvedMediaKey(c) || getGroupPlatform(c) != service.PlatformKling {
					c.AbortWithStatus(http.StatusNotFound)
					return
				}
				target(c)
			}}
		}
		return []gin.HandlerFunc{
			prepare, bodyLimit, clientRequestID, opsErrorLogger, endpointNorm,
			gin.HandlerFunc(apiKeyAuth), deliveries.Capture, billableUsageResponse,
			groupModelAllowlist, rejectConflictingFields, compositeTarget, requireGroup, func(c *gin.Context) { deliveries.Run(c, target) },
		}
	}

	studio := r.Group("/api/v1/image-studio")
	studio.Use(gin.HandlerFunc(jwtAuth))
	studio.Use(middleware.BackendModeUserGuard(settingService))
	// 面板级限流:防止单会话高频刷 models/EnsureImageStudioKey 的 DB 查询。
	// 按密钥的配额与限流由下方重放的网关中间件链兜底。
	studio.Use(panelRateLimiter.Global())
	{
		studio.GET("/submissions/:submission_id", deliveries.Lookup)
		studio.GET("/models", func(c *gin.Context) {
			h.Gateway.ImageStudioModels(c, apiKeyService)
		})
		// 代理下载上游图片 CDN(如 imgen.x.ai),规避浏览器 CORS;仅 JWT 鉴权,不走网关计费链
		studio.GET("/asset", func(c *gin.Context) {
			h.Gateway.ImageStudioAsset(c)
		})
		studio.GET("/tasks/:request_id", relay("/v1/images/generations/:request_id", func(c *gin.Context) { h.OpenAIGateway.UnifiedImageLookup(c, false) })...)
		studio.GET("/tasks/:request_id/content", relay("/v1/images/generations/:request_id", func(c *gin.Context) { h.OpenAIGateway.UnifiedImageLookup(c, true) })...)
		studio.POST("/tasks/:request_id/approve", relay("/v1/images/generations/:request_id", h.OpenAIGateway.UnifiedImageApprove)...)
		studio.POST("/generations", relay(handler.EndpointImagesGenerations, imagesTarget)...)
		studio.POST("/edits", relay(handler.EndpointImagesEdits, imagesTarget)...)
	}
}
