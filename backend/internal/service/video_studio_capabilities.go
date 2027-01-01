package service

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/videocaps"
	"github.com/tidwall/gjson"
	_ "golang.org/x/image/webp"
)

type VideoCapabilities = videocaps.VideoCapabilities
type VideoReferenceLimits = videocaps.VideoReferenceLimits

func VideoCapabilityModelID(model string) string { return videocaps.VideoCapabilityModelID(model) }
func VideoStudioCapabilities(model string) map[string]VideoCapabilities {
	return videocaps.VideoStudioCapabilities(model)
}

// Only quote prices with a verified billing source. Do not invent a default
// for models whose account-specific pricing is not exposed to the workbench.
func VideoStudioUnitPrices(model string, group *Group) map[string]float64 {
	if group == nil {
		return nil
	}
	// Estimates follow the same multiplier selection as actual video billing.
	// RateMultiplier may already contain the user's override, resolved by the caller.
	multiplier := resolveVideoRateMultiplier(&APIKey{Group: group}, group.RateMultiplier)
	prices := map[string]float64{}
	for _, resolution := range []string{"480p", "720p", "1080p", "4k"} {
		price := LookupVideoModelPrice(group.VideoModelPrices, model, resolution)
		if price == nil && resolution != VideoBillingResolution4K {
			price = group.GetVideoPrice(resolution)
		}
		if MediaPriceConfigured(price) {
			prices[resolution] = *price * math.Max(0, multiplier)
		} else if price == nil {
			price, ok := getDefaultGrokImagineVideoPrice(model, resolution)
			if !ok {
				continue
			}
			prices[resolution] = price * math.Max(0, multiplier)
		}
	}
	return prices
}

func ValidateVideoStudioRequest(body []byte) error {
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return fmt.Errorf("invalid video request")
	}
	if gjson.GetBytes(body, "draft_id").Exists() {
		return validateKlingStudioDraft(body)
	}
	model := gjson.GetBytes(body, "model").String()
	mode := VideoStudioRequestMode(body)
	if mode == "motion" {
		_, _, _, err := buildKlingMotionRequest(body)
		return err
	}
	if err := ValidateVideoReferences(body); err != nil {
		return err
	}
	verified := VideoStudioCapabilities(model)
	caps, known := verified[mode]
	if !known {
		if len(verified) > 0 {
			return fmt.Errorf("video mode is not supported by %s", model)
		}
		return nil
	} // Custom models are validated by their upstream.
	d := gjson.GetBytes(body, "duration")
	if d.Type != gjson.Number || d.Float() != float64(d.Int()) || !slices.Contains(caps.Durations, int(d.Int())) {
		return fmt.Errorf("duration is not supported by %s; allowed whole seconds: %v", model, caps.Durations)
	}
	res := gjson.GetBytes(body, "resolution").String()
	if res != "" && !slices.Contains(caps.Resolutions, res) {
		return fmt.Errorf("resolution is not supported by %s", model)
	}
	if ratio := gjson.GetBytes(body, "aspect_ratio").String(); ratio != "" && !slices.Contains(caps.Ratios, ratio) {
		return fmt.Errorf("aspect ratio is inherited from the image or unsupported by %s", model)
	}
	// Some models animate a first frame without a prompt.
	if p := gjson.GetBytes(body, "prompt").String(); len([]rune(p)) > caps.PromptMax || strings.TrimSpace(p) == "" && (mode != "i2v" || !caps.PromptOptional) {
		return fmt.Errorf("prompt must contain 1–%d characters", caps.PromptMax)
	}
	if v := gjson.GetBytes(body, "mode"); v.Exists() && v.String() != "std" && !slices.Contains(caps.Modes, v.String()) {
		return fmt.Errorf("generation mode is not supported by %s", model)
	}
	if v := gjson.GetBytes(body, "sound"); v.Exists() {
		if !caps.Sound && !caps.NativeAudio || (v.String() != "on" && v.String() != "off") {
			return fmt.Errorf("sound is not supported by %s", model)
		}
		if res == "" {
			res = caps.DefaultResolution
		}
		// Native audio is present at every resolution; upstream warns when sound=off cannot silence it.
		if v.String() == "on" && !caps.NativeAudio && !slices.Contains(caps.AudioResolutions, res) {
			return fmt.Errorf("sound is not supported at %s", res)
		}
	}
	// Each output is billed, so an unsupported count must fail instead of being dropped.
	if v := gjson.GetBytes(body, "video_count"); v.Exists() {
		if limit := max(1, caps.MaxOutputs); v.Type != gjson.Number || v.Float() != float64(v.Int()) || v.Int() < 1 || v.Int() > int64(limit) {
			return fmt.Errorf("video_count must be a whole number from 1 to %d for %s", limit, model)
		}
	}
	if gjson.GetBytes(body, "negative_prompt").String() != "" && !caps.NegativePrompt {
		return fmt.Errorf("negative prompt is not supported by %s", model)
	}
	if gjson.GetBytes(body, "cfg_scale").Exists() && !caps.CFGScale {
		return fmt.Errorf("cfg scale is not supported by %s", model)
	}
	if tail := gjson.GetBytes(body, "image_tail"); tail.Exists() && tail.Type != gjson.Null {
		if mode != "i2v" {
			return fmt.Errorf("image_tail requires image")
		}
		if caps.References == nil || !slices.Contains(caps.References.ImageSlots, "tail_image") {
			return fmt.Errorf("image_tail is not supported by %s", model)
		}
		// The aspect ratio limit applies to the first frame only.
		tailCaps := caps
		tailCaps.ImageMinAspect, tailCaps.ImageMaxAspect = 0, 0
		if err := validateVideoFrame(videoFrameURL(tail), tailCaps, "last frame"); err != nil {
			return err
		}
	}
	if mode == "i2v" && gjson.GetBytes(body, "image").Exists() {
		return validateVideoFirstFrame(gjson.GetBytes(body, "image.url").String(), caps)
	}
	return nil
}

// videoFrameURL reads a frame sent as a URL string or as {"url": ...}.
func videoFrameURL(frame gjson.Result) string {
	if frame.IsObject() {
		frame = frame.Get("url")
	}
	if frame.Type != gjson.String {
		return ""
	}
	return strings.TrimSpace(frame.String())
}

func validateVideoFirstFrame(url string, caps VideoCapabilities) error {
	return validateVideoFrame(url, caps, "first frame")
}

// Workbench uploads are inline images: inspect their actual bytes before any
// upstream submission. Remote image URLs remain an upstream API feature.
func validateVideoFrame(url string, caps VideoCapabilities, label string) error {
	parts := strings.SplitN(url, ",", 2)
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "data:image/") || !strings.HasSuffix(parts[0], ";base64") {
		return fmt.Errorf("%s must be an uploaded PNG, JPEG or WebP image", label)
	}
	if len(parts[1]) > base64.StdEncoding.EncodedLen(caps.ImageMaxBytes) {
		return fmt.Errorf("%s exceeds the model size limit", label)
	}
	data, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil || len(data) > caps.ImageMaxBytes {
		return fmt.Errorf("invalid %s or image size exceeded", label)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg" && format != "webp") {
		return fmt.Errorf("%s must be a valid PNG, JPEG or WebP image", label)
	}
	if min(config.Width, config.Height) < caps.ImageMinEdge || (caps.ImageMaxEdge > 0 && max(config.Width, config.Height) > caps.ImageMaxEdge) {
		return fmt.Errorf("%s dimensions are unsupported; minimum edge is %d pixels", label, caps.ImageMinEdge)
	}
	ratio := float64(config.Width) / float64(config.Height)
	if (caps.ImageMinAspect > 0 && ratio < caps.ImageMinAspect) || (caps.ImageMaxAspect > 0 && ratio > caps.ImageMaxAspect) {
		return fmt.Errorf("%s aspect ratio is unsupported by this model", label)
	}
	return nil
}
