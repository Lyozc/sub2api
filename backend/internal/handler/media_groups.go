package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Entry credentials never grant access to a source group on their own.
// Resolve from current user grants. Explicit source ordering is applied
// to new jobs. Saved tasks still use their original group and owner.
func (h *GatewayHandler) mediaSources(ctx context.Context, key *service.APIKey) ([]service.Group, error) {
	if key.Group.Platform == service.MediaImage {
		return h.apiKeyService.ImageStudioGroups(ctx, key.UserID)
	}
	return h.apiKeyService.VideoStudioGroups(ctx, key.UserID)
}

type studioMediaSourceKey struct{}
type requestedMediaModelKey struct{}

// WithStudioMediaSource pins a saved canvas job to its quoted source. The
// request still needs current group access and must pass model admission.
func WithStudioMediaSource(ctx context.Context, groupID int64) context.Context {
	return context.WithValue(ctx, studioMediaSourceKey{}, groupID)
}

func mediaRoute(kind, method, path string) string {
	if strings.HasPrefix(path, "/v1/") {
		path = strings.TrimPrefix(path, "/v1")
	}
	switch method {
	case http.MethodGet:
		switch path {
		case "/models", "/models/:model", "/usage", "/sub2api/billing":
			return "entry"
		case "/images/generations/:request_id", "/images/generations/:request_id/content":
			if kind == service.MediaImage {
				return "task"
			}
		case "/video-models":
			if kind == service.MediaVideo {
				return "entry"
			}
		case "/videos/:request_id", "/videos/:request_id/content", "/videos/generations/:request_id", "/videos/generations/:request_id/content", "/videos/edits/:request_id", "/videos/edits/:request_id/content", "/videos/extensions/:request_id", "/videos/extensions/:request_id/content":
			if kind == service.MediaVideo {
				return "task"
			}
		}
	case http.MethodPost:
		switch path {
		case "/videos/assets":
			if kind == service.MediaVideo {
				return "asset"
			}
		case "/images/generations", "/images/edits":
			if kind == service.MediaImage {
				return "model"
			}
		case "/videos", "/videos/generations", "/videos/edits", "/videos/extensions":
			if kind == service.MediaVideo {
				return "model"
			}
		case "/images/generations/:request_id/approve":
			if kind == service.MediaImage {
				return "task"
			}
		case "/videos/:request_id/approve":
			if kind == service.MediaVideo {
				return "task"
			}
		}
	}
	return ""
}

func (h *GatewayHandler) ResolveMediaGroup(c *gin.Context, key *service.APIKey) *service.Group {
	kind := key.Group.Platform
	c.Set(mediaEntryPolicyKey, key.Group.ModelAllowlist)
	path := c.FullPath()
	// JWT Studio relays may omit the legacy source hint. Only translate
	// known routes, never an arbitrary URL or client-supplied platform.
	switch path {
	case "/api/v1/image-studio/generations":
		path = "/v1/images/generations"
	case "/api/v1/image-studio/edits":
		path = "/v1/images/edits"
	case "/api/v1/image-studio/tasks/:request_id":
		path = "/v1/images/generations/:request_id"
	case "/api/v1/image-studio/tasks/:request_id/approve":
		path = "/v1/images/generations/:request_id/approve"
	case "/api/v1/image-studio/tasks/:request_id/content":
		path = "/v1/images/generations/:request_id/content"
	case "/api/v1/video-studio/dreamina/assets", "/api/v1/video-studio/kling/reference-media":
		path = "/v1/videos/assets"
	case "/api/v1/video-studio/generations", "/api/v1/video-studio/dreamina/quotes":
		path = "/v1/videos"
	case "/api/v1/video-studio/tasks/:request_id":
		path = "/v1/videos/:request_id"
	case "/api/v1/video-studio/tasks/:request_id/content":
		path = "/v1/videos/:request_id/content"
	}
	route := mediaRoute(kind, c.Request.Method, path)
	if route == "entry" {
		return key.Group
	}
	if route == "" {
		middleware.AbortWithError(c, 403, "MEDIA_SCOPE", "Use the matching image or video endpoint")
		return nil
	}
	ctx := c.Request.Context()
	groups, err := h.mediaSources(ctx, key)
	if err != nil {
		if errors.Is(err, service.ErrImageStudioNoImageGroup) || errors.Is(err, service.ErrVideoStudioNoVideoGroup) {
			middleware.AbortWithError(c, 403, "MEDIA_GROUP_ACCESS", "No accessible media group")
		} else {
			middleware.AbortWithError(c, 503, "MEDIA_UNAVAILABLE", "Media catalog unavailable")
		}
		return nil
	}
	if selected, ok := ctx.Value(studioMediaSourceKey{}).(int64); ok {
		for i := range groups {
			if groups[i].ID == selected {
				groups = groups[i : i+1]
				break
			}
		}
		if len(groups) != 1 || groups[0].ID != selected {
			return nil
		}
	}
	if route == "task" {
		group, lookupErr := h.mediaTaskSource(ctx, key, groups, c.Param("request_id"))
		if lookupErr != nil {
			c.Header("Retry-After", "5")
			middleware.AbortWithError(c, 503, "MEDIA_STORAGE_UNAVAILABLE", "Unable to verify the original task. Retry this lookup.")
			return nil
		}
		return group
	}
	var model string
	if route == "asset" {
		model = strings.TrimSpace(c.Query("model"))
		if model == "" || len(c.QueryArray("model")) != 1 {
			middleware.AbortWithError(c, 400, "MODEL_REQUIRED", "Supply one video model for this upload")
			return nil
		}
	} else {
		model = middleware.MediaRequestModel(c)
	}
	if kind == service.MediaVideo && service.IsKling45Model(model) {
		model = service.KlingModel45
	}
	if model == "" || !key.Group.ModelAllowlist.Allows(model) {
		return nil
	}
	// Avoid unrelated relay discovery (and its timeout) on a paid request.
	ctx = context.WithValue(ctx, requestedMediaModelKey{}, model)
	groups = slices.DeleteFunc(groups, func(g service.Group) bool { return !g.ModelAllowlist.Allows(model) })
	var catalog []mediaModel
	if kind == service.MediaImage {
		catalog = h.imageCatalog(ctx, groups, key.UserID, true)
	} else {
		catalog = h.videoCatalog(ctx, groups, key.UserID, h.openAIGatewayService)
	}
	for _, item := range filterEntryModels(catalog, key.Group) {
		if item.ID != model {
			continue
		}
		if route == "asset" {
			if c.FullPath() == "/api/v1/video-studio/kling/reference-media" {
				if item.Platform != service.PlatformKling || item.Provider == "dreamina" {
					return nil
				}
			} else if item.Provider != "dreamina" {
				return nil
			}
		} else if kind == service.MediaVideo {
			if !admitVideoOption(c, item) {
				return nil
			}
		} else if !admitImageOption(c, item) {
			return nil
		}
		if kind == service.MediaImage && item.Platform == service.PlatformKling && strings.HasSuffix(path, "/edits") {
			middleware.AbortWithError(c, 400, "IMAGE_EDIT_UNSUPPORTED", "This model only supports text-to-image")
			return nil
		}
		c.Set(mediaModelKey, item)
		for i := range groups {
			if groups[i].ID == item.GroupID {
				return &groups[i]
			}
		}
	}
	return nil
}

const mediaModelKey = "sub2api.resolved_media_model"
const mediaEntryPolicyKey = "sub2api.media_entry_policy"

func filterEntryModels(items []mediaModel, entry *service.Group) []mediaModel {
	out := make([]mediaModel, 0, len(items))
	for _, m := range items {
		if !entry.ModelAllowlist.Allows(m.ID) {
			continue
		}
		if m.Platform == service.PlatformFlow && !entry.ModelAllowlist.Allows(m.ID+"-extend") {
			delete(m.Capabilities, "extend")
		}
		out = append(out, m)
	}
	return out
}

// Reject an explicit tier with no quoted rate instead of falling back to a
// generic price. Token-priced models have no per-image price table.
func admitImageOption(c *gin.Context, m mediaModel) bool {
	if m.ImageCapabilities != nil || len(m.UnitPrices) == 0 {
		return true
	}
	body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		middleware.AbortWithError(c, 400, "INVALID_IMAGE_REQUEST", "Invalid image request")
		return false
	}
	requestmodel.ResetRequestBody(c.Request, body)
	info := service.ParseGrokMediaRequest(c.GetHeader("Content-Type"), body)
	tier, explicit := service.ClassifyImageBillingTier(info.Size)
	if m.Platform == service.PlatformGrok {
		if info.ImageResolution != "" {
			tier, explicit = service.ClassifyImageBillingTier(info.ImageResolution)
		} else if tier == "4K" || tier == "8K" {
			tier = "2K"
		}
	}
	if !explicit {
		tier = "auto"
	}
	if _, ok := m.UnitPrices[strings.ToLower(tier)]; !ok {
		middleware.AbortWithError(c, 400, "IMAGE_PRICE_REQUIRED", "No configured image rate for this resolution")
		return false
	}
	return true
}

func admitVideoOption(c *gin.Context, m mediaModel) bool {
	body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		middleware.AbortWithError(c, 400, "INVALID_VIDEO_REQUEST", "Invalid video request")
		return false
	}
	requestmodel.ResetRequestBody(c.Request, body)
	mode := service.VideoStudioRequestMode(body)
	if gjson.GetBytes(body, "source_task_id").Exists() {
		mode = "extend"
	}
	if m.Provider == "dreamina" {
		switch gjson.GetBytes(body, "mode").String() {
		case "m2v":
			mode = "reference"
		case "first_last_frame":
			mode = "i2v"
		}
	}
	caps, ok := m.Capabilities[mode]
	resolution := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "resolution").String()))
	if gjson.GetBytes(body, "draft_id").Exists() && service.IsKling45Model(m.ID) {
		resolution = "1080p"
	}
	if resolution == "" {
		resolution = caps.DefaultResolution
	}
	prices := m.UnitPrices
	if gjson.GetBytes(body, "mode").String() == "pro" {
		prices = m.ProUnitPrices
	}
	_, priced := prices[resolution]
	if !ok || !priced || !slices.Contains(caps.Resolutions, resolution) {
		middleware.AbortWithError(c, 400, "VIDEO_PARAMETER_INVALID", "Unsupported or unpriced video mode or resolution")
		return false
	}
	return true
}

func (h *GatewayHandler) mediaTaskSource(ctx context.Context, key *service.APIKey, groups []service.Group, id string) (*service.Group, error) {
	if id == "" || h.openAIGatewayService == nil {
		return nil, nil
	}
	gateway := h.openAIGatewayService
	var match *service.Group
	for i := range groups {
		g := &groups[i]
		found := false
		image := key.Group != nil && key.Group.Platform == service.MediaImage
		switch {
		case strings.HasPrefix(id, klingImageTaskPrefix):
			if !image || g.Platform != service.PlatformKling {
				continue
			}
			var draft klingImageReceipt
			ok, err := gateway.LoadDreaminaStudioBinding(ctx, g.ID, key.UserID, "kling-image", strings.TrimPrefix(id, klingImageTaskPrefix), &draft)
			if err != nil {
				return nil, err
			}
			found = ok && draft.KeyID == key.ID && key.Group.ModelAllowlist.Allows(draft.Model) && g.ModelAllowlist.Allows(draft.Model)
		case strings.HasPrefix(id, dreaminaTaskPrefix):
			taskID := strings.TrimPrefix(id, dreaminaTaskPrefix)
			if g.Platform != service.PlatformKling || !service.IsDreaminaTaskID(taskID) {
				continue
			}
			var draft service.DreaminaStudioDraft
			ok, err := gateway.LoadDreaminaStudioBinding(ctx, g.ID, key.UserID, "task", taskID, &draft)
			if err != nil {
				return nil, err
			}
			found = ok && (draft.APIKeyID == 0 || draft.APIKeyID == key.ID) && ((image && draft.Media == "images") || (!image && (draft.Media == "" || draft.Media == "videos")))
			if found && len(draft.Plan) > 0 {
				model := gjson.GetBytes(draft.Plan, "model").String()
				found = (key.Group == nil || key.Group.ModelAllowlist.Allows(model)) && g.ModelAllowlist.Allows(model)
			}
		case image:
			continue
		case g.Platform == service.PlatformFlow:
			t, ok, err := gateway.LoadFlowTask(ctx, g.ID, key.UserID, id)
			if err != nil {
				return nil, err
			}
			found = ok && (t.APIKeyID == 0 || t.APIKeyID == key.ID) && (key.Group == nil || key.Group.ModelAllowlist.Allows(t.Model)) && g.ModelAllowlist.Allows(t.Model)
		default:
			taskID := id
			if service.IsFlowTaskID(id) {
				continue
			}
			if g.Platform == service.PlatformKling || g.Platform == service.PlatformComposite {
				_, parsed, err := service.ParseKlingStudioTaskID(id)
				if err == nil {
					taskID = parsed
				}
			}
			account, err := gateway.ResolveGrokMediaVideoRequestAccount(ctx, &g.ID, taskID, key.UserID, key.ID)
			if err != nil && !errors.Is(err, service.ErrStickySessionNotFound) {
				return nil, err
			}
			found = err == nil && account > 0
		}
		if found {
			// Ambiguous task IDs must never select a different account.
			if match != nil {
				return nil, nil
			}
			match = g
		}
	}
	return match, nil
}

// MediaKeyModels exposes only the selected media class and strips internal
// group IDs. Both /models and /video-models use the same catalog as Studio.
func (h *GatewayHandler) MediaKeyModels(c *gin.Context) bool {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil || key.Group == nil || !service.IsMediaGroup(key.Group.Platform) {
		return false
	}
	ctx := c.Request.Context()
	groups, err := h.mediaSources(ctx, key)
	if err != nil {
		middleware.AbortWithError(c, 403, "MEDIA_UNAVAILABLE", "No accessible media group")
		return true
	}
	var models []mediaModel
	if key.Group.Platform == service.MediaImage {
		models = h.imageCatalog(ctx, groups, key.UserID, true)
	} else {
		models = h.videoCatalog(ctx, groups, key.UserID, h.openAIGatewayService)
	}
	items := make([]gin.H, 0, len(models))
	target := c.Param("model")
	for _, m := range filterEntryModels(models, key.Group) {
		provider := m.Provider
		if provider == "" {
			provider = m.Platform
		}
		row := gin.H{"id": m.ID, "object": "model", "owned_by": provider, "provider": provider}
		if m.ImageCapabilities != nil {
			row["image_capabilities"] = m.ImageCapabilities
			row["async"] = true
		}
		if len(m.UnitPrices) > 0 {
			row["unit_prices"] = m.UnitPrices
		}
		if len(m.ProUnitPrices) > 0 {
			row["pro_unit_prices"] = m.ProUnitPrices
		}
		if len(m.Capabilities) > 0 {
			row["capabilities"] = m.Capabilities
		}
		if target == m.ID {
			c.JSON(200, row)
			return true
		}
		items = append(items, row)
	}
	if target != "" {
		middleware.AbortWithError(c, 404, "MODEL_NOT_FOUND", "Model unavailable")
		return true
	}
	c.JSON(200, gin.H{"object": "list", "data": items})
	return true
}

func mediaSourcesForKind(groups []service.Group, kind string) []service.Group {
	var out []service.Group
	for i := range groups {
		if service.MediaSource(&groups[i], kind) {
			out = append(out, groups[i])
		}
	}
	return out
}

// Mixed chat groups remain selectable. Only collapse a source when its
// advertised media kinds are covered by the user's entry groups.
func mediaOnlyGroup(g *service.Group, groups []service.Group) bool {
	image := service.MediaEntry(groups, service.MediaImage) != nil && service.MediaSource(g, service.MediaImage)
	video := service.MediaEntry(groups, service.MediaVideo) != nil && service.MediaSource(g, service.MediaVideo)
	if !image && !video {
		return false
	}
	if service.IsTestMediaSource(g) && !g.ModelAllowlistEnabled() {
		return true
	}
	if g.Platform == service.PlatformFlow {
		return video
	}
	if g.Platform == service.PlatformKling {
		return image && video
	}
	if g.Platform == service.PlatformMuse && image && video {
		return true
	}
	if !g.ModelAllowlistEnabled() || len(g.ModelAllowlist.Models) == 0 {
		return false
	}
	for _, id := range g.ModelAllowlist.Models {
		base := strings.TrimSuffix(id, "-extend")
		if service.MediaEntry(groups, service.MediaVideo) != nil && service.IsFlowModel(base) {
			continue
		}
		if image && (isImageStudioModel(id, g.Platform) || service.KlingImageCapabilities(id) != nil) || video && isVideoStudioModel(id, g.Platform) {
			continue
		}
		return false
	}
	return true
}
