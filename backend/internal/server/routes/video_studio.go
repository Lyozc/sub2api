package routes

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterVideoStudioRoutes 注册视频工作台的会话直通接口(/api/v1/video-studio/*)。
//
// 与 image_studio.go 同一桥接模式:JWT 鉴权后确保用户名下存在「视频工作台」密钥,
// 以该密钥身份重放网关中间件链,复用 Grok/Kling 媒体转发
// (提交/状态/内容),调度计费与外部直连密钥口径一致。
func RegisterVideoStudioRoutes(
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

	// 工作台单独按分组平台分发,不改变对外 /v1/videos 的平台约束。
	videoTarget := func(c *gin.Context) {
		if getGroupPlatform(c) == service.PlatformFlow {
			h.OpenAIGateway.FlowCreate(c)
			return
		}
		platform := getGroupPlatform(c)
		if platform == service.PlatformKling {
			h.OpenAIGateway.KlingStudioGeneration(c)
			return
		}
		if platform == service.PlatformComposite && c.Request != nil && c.Request.Body != nil {
			body, err := io.ReadAll(c.Request.Body)
			if err == nil {
				c.Request.Body = pkghttputil.NewPrereadBody(body)
				if service.IsKlingVideoModel(service.KlingRequestModel(body)) {
					h.OpenAIGateway.KlingStudioGeneration(c)
					return
				}
			}
		}
		if platform == service.PlatformGrok || platform == service.PlatformMuse || platform == service.PlatformComposite {
			h.OpenAIGateway.GrokVideoGeneration(c)
			return
		}
		service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{
				"type":    "not_found_error",
				"message": "Videos API is not supported for this platform",
			},
		})
	}
	videoStatusTarget := func(c *gin.Context) {
		if getGroupPlatform(c) == service.PlatformFlow {
			h.OpenAIGateway.FlowLookup(c, false)
			return
		}
		if getGroupPlatform(c) == service.PlatformComposite {
			h.OpenAIGateway.VideoStudioCompositeQuery(c, false)
			return
		}
		if getGroupPlatform(c) == service.PlatformKling {
			h.OpenAIGateway.KlingStudioStatus(c)
			return
		}
		if platform := getGroupPlatform(c); platform == service.PlatformGrok || platform == service.PlatformMuse || platform == service.PlatformComposite {
			h.OpenAIGateway.GrokVideoStatus(c)
			return
		}
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{
				"type":    "not_found_error",
				"message": "Videos API is not supported for this platform",
			},
		})
	}
	videoContentTarget := func(c *gin.Context) {
		if getGroupPlatform(c) == service.PlatformFlow {
			h.OpenAIGateway.FlowLookup(c, true)
			return
		}
		if getGroupPlatform(c) == service.PlatformComposite {
			h.OpenAIGateway.VideoStudioCompositeQuery(c, true)
			return
		}
		if getGroupPlatform(c) == service.PlatformKling {
			h.OpenAIGateway.KlingStudioContent(c)
			return
		}
		if platform := getGroupPlatform(c); platform == service.PlatformGrok || platform == service.PlatformMuse || platform == service.PlatformComposite {
			h.OpenAIGateway.GrokVideoContent(c)
			return
		}
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{
				"type":    "not_found_error",
				"message": "Videos API is not supported for this platform",
			},
		})
	}

	// resolveStudioKey 按 X-Video-Studio-Group 头选定视频分组并确保对应工作台密钥;
	// 未带头时回落到第一个视频分组。密钥按分组绑定(网关限制单密钥同平台),
	// 因此多个视频分组同台时由前端按模型所属分组传该头。
	resolveStudioKey := func(c *gin.Context, userID int64, dreamina bool) (*service.APIKey, error) {
		groups, err := apiKeyService.VideoStudioGroups(c.Request.Context(), userID)
		if err != nil {
			return nil, err
		}
		if len(groups) == 0 {
			return nil, fmt.Errorf("no available video group")
		}
		chosen := groups[0]
		idStr := strings.TrimSpace(c.GetHeader("X-Video-Studio-Group"))
		if dreamina && idStr == "" {
			idStr = strings.TrimSpace(c.Query("group_id"))
		}
		if dreamina && idStr == "" {
			return nil, fmt.Errorf("a Kling video group is required")
		}
		if idStr != "" {
			gid, parseErr := strconv.ParseInt(idStr, 10, 64)
			found := false
			if parseErr == nil {
				for _, g := range groups {
					if g.ID == gid {
						chosen = g
						found = true
						break
					}
				}
			}
			if !found {
				return nil, fmt.Errorf("requested video group is unavailable")
			}
		}
		if dreamina && chosen.Platform != service.PlatformKling {
			return nil, fmt.Errorf("requested group is not a Kling video group")
		}
		return apiKeyService.EnsureVideoStudioKeyForGroup(c.Request.Context(), userID, chosen.ID)
	}

	relayWithLimit := func(canonicalPath string, pathSuffix string, limit gin.HandlerFunc, target gin.HandlerFunc) []gin.HandlerFunc {
		prepare := func(c *gin.Context) {
			subject, ok := middleware.GetAuthSubjectFromContext(c)
			if !ok {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "User not authenticated"})
				return
			}
			apiKey, err := resolveStudioKey(c, subject.UserID, strings.HasPrefix(canonicalPath, "/dreamina/"))
			if err != nil {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"message": err.Error()})
				return
			}

			origPath := c.Request.URL.Path
			// 状态/内容查询的 request_id 在路径里,拼到规范网关路径之后再改写。
			reqID := c.Param("request_id")
			if reqID != "" {
				c.Request.URL.Path = canonicalPath + "/" + reqID + pathSuffix
			} else {
				c.Request.URL.Path = canonicalPath
			}
			defer func() { c.Request.URL.Path = origPath }()
			c.Request.Header.Set("Authorization", "Bearer "+apiKey.Key)
			c.Next()
		}
		validateFields := rejectConflictingFields
		if canonicalPath == "/dreamina/v1/assets" {
			validateFields = func(c *gin.Context) { c.Next() }
		}
		return []gin.HandlerFunc{
			prepare, limit, clientRequestID, opsErrorLogger, endpointNorm,
			gin.HandlerFunc(apiKeyAuth), billableUsageResponse, groupModelAllowlist, validateFields,
			compositeTarget, requireGroup, target,
		}
	}
	relay := func(canonicalPath string, pathSuffix string, target gin.HandlerFunc) []gin.HandlerFunc {
		return relayWithLimit(canonicalPath, pathSuffix, bodyLimit, target)
	}

	studio := r.Group("/api/v1/video-studio")
	studio.Use(gin.HandlerFunc(jwtAuth))
	studio.Use(middleware.BackendModeUserGuard(settingService))
	studio.Use(panelRateLimiter.Global())
	{
		studio.GET("/models", relay("/v1/models", "", func(c *gin.Context) {
			h.Gateway.VideoStudioModels(c, apiKeyService, h.OpenAIGateway)
		})...)
		studio.POST("/generations", relay(handler.EndpointVideos, "", func(c *gin.Context) { handler.VideoStudioGenerationOnce(c, videoTarget) })...)
		studio.GET("/submissions/:submission_id", handler.VideoStudioSubmission)
		studio.GET("/tasks/:request_id", relay("/v1/videos", "", videoStatusTarget)...)
		studio.GET("/tasks/:request_id/content", relay("/v1/videos", "/content", videoContentTarget)...)
		dreamina := studio.Group("/dreamina")
		dreamina.POST("/assets", relayWithLimit("/dreamina/v1/assets", "", middleware.RequestBodyLimit(min(cfg.Gateway.MaxBodySize, service.DreaminaMaxAssetBytes)), h.OpenAIGateway.DreaminaStudioAssets)...)
		dreamina.POST("/quotes", relayWithLimit("/dreamina/v1/videos", "", middleware.RequestBodyLimit(min(cfg.Gateway.MaxBodySize, service.DreaminaMaxRequestBytes)), h.OpenAIGateway.DreaminaStudioQuotes)...)
		dreamina.POST("/quotes/:request_id/approve", relayWithLimit("/dreamina/v1/videos", "", middleware.RequestBodyLimit(4096), h.OpenAIGateway.DreaminaStudioApprove)...)
		dreamina.GET("/tasks/:request_id", relay("/dreamina/v1/videos", "", func(c *gin.Context) { h.OpenAIGateway.DreaminaStudioTask(c, false) })...)
		dreamina.GET("/tasks/:request_id/content", relay("/dreamina/v1/videos", "/content", func(c *gin.Context) { h.OpenAIGateway.DreaminaStudioTask(c, true) })...)
	}
}
