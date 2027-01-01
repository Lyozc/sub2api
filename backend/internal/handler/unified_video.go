package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	dreaminaTaskPrefix = "dreamina:"
	unifiedDreaminaKey = "sub2api.unified_dreamina_video"
)

// UnifiedKlingVideo routes only keys already admitted to the Kling platform.
// An unknown Dreamina ID must still pass the relay catalog and group allowlist.
func (h *OpenAIGatewayHandler) UnifiedKlingVideo(c *gin.Context) {
	body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		if !middleware.RejectRequestBodyReadError(c, "unified_video", err) {
			h.errorResponse(c, 400, "invalid_request_error", "Unable to read video request")
		}
		return
	}
	model := gjson.GetBytes(body, "model")
	if !gjson.ValidBytes(body) || model.Type != gjson.String || strings.TrimSpace(model.String()) == "" || gjson.GetBytes(body, "model_name").Exists() {
		h.errorResponse(c, 400, "invalid_request_error", "Use a single model field for /v1/videos")
		return
	}
	if service.IsKlingVideoModel(model.String()) {
		if !gjson.GetBytes(body, "duration").Exists() && !gjson.GetBytes(body, "draft_id").Exists() && service.VideoStudioRequestMode(body) != "motion" {
			body, err = sjson.SetBytes(body, "duration", 5)
		}
		if err == nil {
			err = service.ValidateVideoStudioRequest(body)
		}
		if err != nil {
			h.errorResponse(c, 400, "invalid_request_error", err.Error())
			return
		}
		endpoint, payload, id, err := service.BuildKlingStudioRequest(body)
		if err != nil {
			h.errorResponse(c, 400, "invalid_request_error", err.Error())
			return
		}
		h.handleKlingResponse(c, endpoint, "", payload, id, "unified")
		return
	}
	if len(body) > service.DreaminaMaxRequestBytes {
		dreaminaStudioError(c, 413, "DREAMINA_REQUEST_SIZE", "Dreamina quote request is too large")
		return
	}
	plan, err := unifiedDreaminaPlan(body)
	if err != nil {
		h.errorResponse(c, 400, "invalid_request_error", err.Error())
		return
	}
	requestmodel.ResetRequestBody(c.Request, plan)
	c.Set(unifiedDreaminaKey, true)
	h.DreaminaQuote(c, "videos")
}

func unifiedDreaminaPlan(body []byte) ([]byte, error) {
	var input struct {
		Model       string                  `json:"model"`
		Prompt      string                  `json:"prompt"`
		Duration    int                     `json:"duration"`
		Resolution  string                  `json:"resolution"`
		AspectRatio string                  `json:"aspect_ratio"`
		Mode        string                  `json:"mode"`
		References  []service.DreaminaAsset `json:"references"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || !json.Valid(body) || input.Model == "" || input.Duration <= 0 || input.Resolution == "" {
		return nil, errors.New("invalid Dreamina parameters: use model, prompt, duration, resolution, aspect_ratio and optional mode, references")
	}
	if input.Mode == "" {
		input.Mode = "t2v"
	}
	if input.AspectRatio == "" && input.Mode != "first_last_frame" {
		input.AspectRatio = "16:9"
	}
	return json.Marshal(service.DreaminaVideoPlan{
		Model: input.Model, Mode: input.Mode, Content: []service.DreaminaTextPart{{Type: "text", Text: input.Prompt}},
		References: input.References, Resolution: input.Resolution, Duration: input.Duration, Ratio: input.AspectRatio,
	})
}

// The prefix selects a parser, never an account. Both adapters still check the
// authenticated user and group against the original task binding.
func (h *OpenAIGatewayHandler) UnifiedKlingQuery(c *gin.Context, content bool) {
	if strings.HasPrefix(c.Param("request_id"), dreaminaTaskPrefix) {
		c.Set(unifiedDreaminaKey, true)
		h.DreaminaTask(c, "videos", content)
		return
	}
	if content {
		h.KlingStudioContent(c)
		return
	}
	h.klingStudioQuery(c, "unified")
}

func (h *OpenAIGatewayHandler) UnifiedVideoApprove(c *gin.Context) {
	if !strings.HasPrefix(c.Param("request_id"), dreaminaTaskPrefix) {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Only Dreamina quotes can be approved")
		return
	}
	c.Set(unifiedDreaminaKey, true)
	h.DreaminaApprove(c, "videos")
}

func writeDreaminaTask(c *gin.Context, value any) {
	if !c.GetBool(unifiedDreaminaKey) {
		c.JSON(http.StatusOK, value)
		return
	}
	// Idempotent replays come back as a JSON object instead of a typed receipt.
	task, ok := value.(dreaminaStudioTaskResponse)
	if !ok {
		raw, err := json.Marshal(value)
		if err != nil || json.Unmarshal(raw, &task) != nil {
			task = dreaminaStudioTaskResponse{}
		}
	}
	if task.DreaminaVideoTask == nil || !service.IsDreaminaTaskID(task.ID) {
		dreaminaStudioError(c, 502, "DREAMINA_INVALID_RECEIPT", "Invalid Dreamina task receipt")
		return
	}
	phase := "processing"
	switch task.Status {
	case "succeeded":
		phase = "completed"
	case "failed", "expired", "cancelled", "canceled", "rejected":
		phase = "failed"
	case "pending", "queued", "submitted":
		phase = "queued"
	}
	if task.Relay.Phase == "awaiting_approval" && phase != "failed" && phase != "completed" {
		phase = "awaiting_approval"
	}
	out := gin.H{"id": dreaminaTaskPrefix + task.ID, "status": phase, "model": task.Model, "provider": "dreamina"}
	if task.PriceEstimate != nil {
		out["price_estimate"] = *task.PriceEstimate
	}
	if task.Relay.MaxCredits != nil {
		out["max_credits"] = *task.Relay.MaxCredits
	}
	if phase == "failed" {
		out["error"] = gin.H{"message": "Dreamina generation failed"}
	}
	c.JSON(http.StatusOK, out)
}
