package handler

import (
	"io"
	"mime"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// A staged upload consumes an upstream slot but never creates a usage receipt.
func (h *OpenAIGatewayHandler) KlingReferenceMedia(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	user, auth := middleware.GetAuthSubjectFromContext(c)
	if !ok || !auth || key == nil {
		h.errorResponse(c, 401, "authentication_error", "Sign in with a Kling group key")
		return
	}
	if key.GroupID == nil || key.Group == nil || key.Group.Platform != service.PlatformKling || !service.GroupAllowsImageGeneration(key.Group) {
		h.errorResponse(c, 403, "permission_error", "Select a media-enabled Kling group")
		return
	}
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if enc := c.GetHeader("Content-Encoding"); err != nil || enc != "" && !strings.EqualFold(enc, "identity") {
		h.errorResponse(c, 415, "invalid_media", "Send uncompressed file bytes")
		return
	}
	switch contentType {
	case "video/mp4", "video/quicktime", "audio/mpeg", "audio/wav", "audio/x-wav":
	default:
		h.errorResponse(c, 415, "invalid_media", "Expected MP4, MOV, MP3 or WAV")
		return
	}
	size := c.Request.ContentLength
	if size < 0 {
		h.errorResponse(c, 411, "length_required", "Content-Length required")
		return
	}
	if size == 0 || size > service.KlingMaxMediaBytes {
		h.errorResponse(c, 413, "invalid_size", "Expected a non-empty file up to 30 MiB")
		return
	}
	model := strings.TrimSpace(c.Query("model"))
	if model != "" && (!service.IsKlingVideoModel(model) || !key.Group.ModelAllowlist.Allows(model)) {
		h.errorResponse(c, 404, "model_not_allowed", "Unavailable Kling model")
		return
	}
	ctx := klingCaller(c.Request.Context(), key, user.UserID)
	selection, err := h.selectKlingAccount(ctx, key, user.UserID, "", model)
	if err != nil || selection == nil || selection.Account == nil {
		h.errorResponse(c, 503, "kling_no_eligible_account", "No eligible Kling relay")
		return
	}
	if selection.ReleaseFunc != nil {
		defer selection.ReleaseFunc()
	}
	resp, err := h.gatewayService.KlingUpload(ctx, selection.Account, c.Request.Body, size, contentType)
	if err != nil {
		h.errorResponse(c, 502, "upload_failed", "Kling upload unavailable")
		return
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || !gjson.ValidBytes(data) || !gjson.GetBytes(data, "code").Exists() || resp.StatusCode < 200 || resp.StatusCode >= 300 && resp.StatusCode < 400 {
		h.errorResponse(c, 502, "upload_failed", "Invalid Kling upload response")
		return
	}
	if resp.StatusCode == 200 && (gjson.GetBytes(data, "code").Raw != "0" || service.ValidateVideoReferenceURL(gjson.GetBytes(data, "data.url").String()) != nil || gjson.GetBytes(data, "data.kind").String() != strings.SplitN(contentType, "/", 2)[0]) {
		h.errorResponse(c, 502, "upload_failed", "Unexpected Kling media URL")
		return
	}
	if value := resp.Header.Get("Retry-After"); value != "" {
		c.Header("Retry-After", value)
	}
	c.Header("Cache-Control", "no-store")
	c.Data(resp.StatusCode, "application/json; charset=utf-8", data)
}
