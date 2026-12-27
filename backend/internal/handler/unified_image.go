package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const klingImageTaskPrefix = "kling-image:"

var klingImageTaskID = regexp.MustCompile("^[A-Za-z0-9_-]{1,160}$")

type klingImageReceipt struct {
	KeyID, AccountID                int64
	Model, BillingModel, Tier, Hash string
	Unit, Actual                    float64
	Created                         time.Time
}

type unifiedImageInput struct {
	Model          string `json:"model"`
	Prompt         string `json:"prompt"`
	N              *int   `json:"n"`
	Resolution     string `json:"resolution"`
	Size           string `json:"size"`
	Ratio          string `json:"aspect_ratio"`
	Quality        string `json:"quality"`
	ResponseFormat string `json:"response_format"`
}

func parseUnifiedImageInput(raw []byte, item mediaModel) (unifiedImageInput, error) {
	var in unifiedImageInput
	fail := func() (unifiedImageInput, error) {
		return in, errors.New("invalid parameters for text-to-image. Use one output and an advertised size and aspect ratio")
	}
	caps := item.ImageCapabilities
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if caps == nil || len(caps.Ratios) == 0 || !json.Valid(raw) || decoder.Decode(&in) != nil || in.Model != item.ID || strings.TrimSpace(in.Prompt) == "" || len([]rune(in.Prompt)) > caps.PromptMax || (in.N != nil && *in.N != 1) || in.ResponseFormat != "" && in.ResponseFormat != "b64_json" {
		return fail()
	}
	if in.Size != "" && in.Size != "auto" {
		res := strings.ToLower(in.Size)
		if strings.Contains(res, "x") {
			tier, ok := service.ClassifyImageBillingTier(res)
			if !ok {
				return fail()
			}
			res = strings.ToLower(tier)
			var width, height int
			if n, err := fmt.Sscanf(strings.ToLower(in.Size), "%dx%d", &width, &height); n != 2 || err != nil || width <= 0 || height <= 0 || width > 8192 || height > 8192 {
				return fail()
			}
			// Studio rounds the short edge to a multiple of 16. Match only a
			// declared aspect within that rounding tolerance.
			matched := ""
			for _, r := range caps.Ratios {
				var a, b int
				if n, _ := fmt.Sscanf(r, "%d:%d", &a, &b); n != 2 || a <= 0 || b <= 0 || a > 1000 || b > 1000 {
					continue
				}
				delta := width*b - height*a
				if delta >= -8*max(a, b) && delta <= 8*max(a, b) {
					matched = r
					break
				}
			}
			if matched == "" || in.Ratio != "" && in.Ratio != matched {
				return fail()
			}
			in.Ratio = matched
		}
		if in.Resolution != "" && !strings.EqualFold(in.Resolution, res) {
			return fail()
		}
		in.Resolution = res
	}
	in.Resolution = strings.ToLower(in.Resolution)
	if in.Resolution == "" || in.Resolution == "auto" {
		in.Resolution = caps.DefaultResolution
	}
	if in.Ratio == "" || in.Ratio == "auto" && !slices.Contains(caps.Ratios, "auto") {
		in.Ratio = caps.Ratios[0]
		if slices.Contains(caps.Ratios, "1:1") {
			in.Ratio = "1:1"
		}
	}
	if !slices.Contains(caps.Resolutions, in.Resolution) || !slices.Contains(caps.Ratios, in.Ratio) {
		return fail()
	}
	if in.Quality == "auto" {
		in.Quality = ""
	}
	if in.Quality != "" && item.Provider != "dreamina" && !strings.HasPrefix(item.ID, "gpt-image-") {
		return fail()
	}
	return in, nil
}

// These providers return task receipts. Quotes always require a separate,
// explicit approval and never turn into paid submissions during polling.
func (h *OpenAIGatewayHandler) UnifiedKlingImage(c *gin.Context) {
	value, _ := c.Get(mediaModelKey)
	item, ok := value.(mediaModel)
	if !ok || item.ImageCapabilities == nil || !middleware.IsResolvedMediaKey(c) {
		h.errorResponse(c, 403, "permission_error", "An image key is required")
		return
	}
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil || len(raw) > service.DreaminaMaxRequestBytes {
		h.errorResponse(c, 400, "invalid_request_error", "Invalid image request")
		return
	}
	in, err := parseUnifiedImageInput(raw, item)
	if err != nil {
		h.errorResponse(c, 400, "invalid_request_error", err.Error())
		return
	}
	if item.Provider == "dreamina" {
		plan, _ := json.Marshal(service.DreaminaVideoPlan{Model: in.Model, Content: []service.DreaminaTextPart{{Type: "text", Text: in.Prompt}}, Resolution: strings.ToUpper(in.Resolution), Ratio: in.Ratio, Quality: in.Quality})
		requestmodel.ResetRequestBody(c.Request, plan)
		c.Set(unifiedDreaminaKey, true)
		h.DreaminaQuote(c, "images")
		return
	}
	payload := gin.H{"model_name": in.Model, "prompt": in.Prompt, "resolution": in.Resolution, "aspect_ratio": in.Ratio, "n": 1}
	if in.Quality != "" {
		payload["quality"] = in.Quality
	}
	body, _ := json.Marshal(payload)
	h.handleKlingResponse(c, service.KlingEndpointImagesGeneration, "", body, in.Model, "unified_image")
}

func (h *OpenAIGatewayHandler) bindKlingImage(c *gin.Context, key *service.APIKey, a *service.Account, result *service.KlingTaskResult, m string, body []byte, usage service.KlingRequestUsage) {
	value, _ := c.Get(mediaModelKey)
	item, ok := value.(mediaModel)
	price, priced := item.UnitPrices[strings.ToLower(usage.ImageInputSize)]
	unit := key.Group.GetImagePrice(usage.ImageInputSize)
	if !ok || !priced || !service.MediaPriceConfigured(unit) || !klingImageTaskID.MatchString(result.TaskID) {
		h.errorResponse(c, 502, "upstream_error", "Unable to verify the image receipt")
		return
	}
	draft := klingImageReceipt{KeyID: key.ID, AccountID: a.ID, Model: m, BillingModel: usage.BillingModel, Tier: usage.ImageInputSize, Unit: *unit, Actual: price, Hash: service.HashUsageRequestPayload(body), Created: time.Now()}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 10*time.Second)
	defer cancel()
	if err := h.gatewayService.StoreDreaminaStudioBinding(ctx, *key.GroupID, key.UserID, "kling-image", result.TaskID, draft); err != nil {
		h.errorResponse(c, 503, "api_error", "Image receipt unavailable. Check the original request.")
		return
	}
	c.JSON(200, gin.H{"id": klingImageTaskPrefix + result.TaskID, "provider": "kling", "model": m, "status": "queued", "price_estimate": price})
}

func (h *OpenAIGatewayHandler) UnifiedImageLookup(c *gin.Context, content bool) {
	id := c.Param("request_id")
	if strings.HasPrefix(id, dreaminaTaskPrefix) {
		c.Set(unifiedDreaminaKey, true)
		h.DreaminaTask(c, "images", content)
		return
	}
	key, subject, ok := h.dreaminaStudioAuth(c)
	if !ok {
		return
	}
	taskID, ok := strings.CutPrefix(id, klingImageTaskPrefix)
	if !ok || !klingImageTaskID.MatchString(taskID) {
		h.errorResponse(c, 404, "not_found_error", "Image task not found")
		return
	}
	ctx := klingCaller(c.Request.Context(), key, subject.UserID)
	var draft klingImageReceipt
	found, err := h.gatewayService.LoadDreaminaStudioBinding(ctx, *key.GroupID, subject.UserID, "kling-image", taskID, &draft)
	if err != nil {
		h.errorResponse(c, 503, "api_error", "Image status unavailable")
		return
	}
	if !found || draft.KeyID != key.ID || !key.Group.ModelAllowlist.Allows(draft.Model) {
		h.errorResponse(c, 404, "not_found_error", "Image task not found")
		return
	}
	a, err := h.gatewayService.DreaminaBoundRelay(ctx, *key.GroupID, draft.AccountID)
	if err != nil {
		h.errorResponse(c, 503, "api_error", "Original image relay unavailable")
		return
	}
	result, err := h.gatewayService.ForwardKling(ctx, nil, a, service.KlingEndpointQueryImageGeneration, taskID, nil)
	if err != nil || result == nil || result.TaskID != taskID {
		h.errorResponse(c, 502, "upstream_error", "Image status unavailable. Retry the original task.")
		return
	}
	state := "processing"
	switch service.NormalizeKlingStatus(result.Status) {
	case "succeed":
		if result.ImageCount < 1 || result.URL == "" {
			h.errorResponse(c, 502, "upstream_error", "Missing image output")
			return
		}
		state = "completed"
	case "failed":
		state = "failed"
	case "submitted", "queued", "pending":
		state = "queued"
	case "processing":
	default:
		h.errorResponse(c, 502, "upstream_error", "Unknown image status")
		return
	}
	var data []byte
	var mime string
	if content {
		if state != "completed" {
			h.errorResponse(c, 409, "invalid_request_error", "Image is not ready")
			return
		}
		data, mime, err = service.KlingImageContent(ctx, result.URL)
		if err != nil {
			h.errorResponse(c, 502, "upstream_error", "Image unavailable. Retry the original download.")
			return
		}
	}
	if state == "completed" {
		sub, _ := middleware.GetSubscriptionFromContext(c)
		result := &service.OpenAIForwardResult{RequestID: id, ResponseID: taskID, Model: draft.Model, BillingModel: draft.BillingModel, ImageEndpoint: true, ImageCount: 1, ImageInputSize: draft.Tier, Duration: time.Since(draft.Created), DreaminaQuoteCost: &service.CostBreakdown{TotalCost: draft.Unit, ActualCost: draft.Actual, BillingMode: string(service.BillingModeImage)}}
		err = h.gatewayService.RecordMediaReceipt(ctx, &service.OpenAIRecordUsageInput{APIKey: key, User: key.User, Subscription: sub, Account: a, Result: result, RequestPayloadHash: draft.Hash, PricingAt: draft.Created, UpstreamEndpoint: "/v1/images/generations", InboundEndpoint: "/v1/images/generations", APIKeyService: h.apiKeyService, QuotaPlatform: service.PlatformKling})
		if err != nil {
			h.errorResponse(c, 503, "api_error", "Image settlement pending. Retry the original task.")
			return
		}
	}
	c.Header("Cache-Control", "private, no-store")
	if content {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Data(http.StatusOK, mime, data)
		return
	}
	c.JSON(200, gin.H{"id": id, "model": draft.Model, "provider": "kling", "status": state})
}

func (h *OpenAIGatewayHandler) UnifiedImageApprove(c *gin.Context) {
	if !strings.HasPrefix(c.Param("request_id"), dreaminaTaskPrefix) {
		h.errorResponse(c, 404, "not_found_error", "Image quote not found")
		return
	}
	c.Set(unifiedDreaminaKey, true)
	h.DreaminaApprove(c, "images")
}
