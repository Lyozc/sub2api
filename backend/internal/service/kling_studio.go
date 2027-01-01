package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

var klingVideoModelPattern = regexp.MustCompile(`^kling-(v[1-4]([.-][0-9]+)*(-flash|-omni|-preview|-turbo)?|4\.0|o1)$`)

func IsKlingVideoModel(model string) bool {
	return IsKling45Model(model) || klingVideoModelPattern.MatchString(strings.ToLower(strings.TrimSpace(model)))
}

// Upgrades restore inputs and duration from a bound output. Reject unrelated
// generation fields so a paid request cannot silently ignore edits.
func validateKlingStudioDraft(body []byte) error {
	if !IsKling45Model(gjson.GetBytes(body, "model").String()) {
		return errors.New("draft_id requires Kling 4.5")
	}
	if _, _, err := KlingDraftSourceTaskID(body); err != nil {
		return err
	}
	seen := map[string]bool{}
	var err error
	gjson.ParseBytes(body).ForEach(func(key, value gjson.Result) bool {
		name := key.String()
		if seen[name] || !(name == "model" || name == "draft_id" || name == "resolution" && value.String() == "1080p") {
			err = errors.New("an upgrade accepts only model, draft_id and optional 1080p resolution")
			return false
		}
		seen[name] = true
		return true
	})
	return err
}

// BuildKlingStudioRequest maps the workbench payload to Kling's native API.
func BuildKlingStudioRequest(body []byte) (KlingEndpoint, []byte, string, error) {
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return "", nil, "", errors.New("request body must be a JSON object")
	}
	if gjson.GetBytes(body, "video_mode").String() == "motion" {
		return buildKlingMotionRequest(body)
	}
	if err := ValidateVideoReferences(body); err != nil {
		return "", nil, "", err
	}
	model := KlingRequestModel(body)
	if gjson.GetBytes(body, "draft_id").Exists() {
		if err := validateKlingStudioDraft(body); err != nil {
			return "", nil, "", err
		}
		payload, err := json.Marshal(map[string]string{"draft_id": gjson.GetBytes(body, "draft_id").String()})
		return KlingEndpointDraftToVideo, payload, KlingModel45, err
	}
	if IsKling45Model(model) {
		model = KlingModel45
	}
	prompt := strings.TrimSpace(gjson.GetBytes(body, "prompt").String())
	caps := VideoStudioCapabilities(model)[VideoStudioRequestMode(body)]
	if !IsKlingVideoModel(model) || prompt == "" && (VideoStudioRequestMode(body) != "i2v" || !caps.PromptOptional) {
		return "", nil, "", errors.New("a Kling video model and prompt are required")
	}
	if duration := gjson.GetBytes(body, "duration"); duration.Exists() {
		if _, ok := positiveKlingDuration(duration); !ok {
			return "", nil, "", errors.New("kling duration must be a positive integer number of seconds")
		}
	}
	// Every requested output is billed, so a count the model cannot honor fails
	// here instead of being dropped from the upstream request.
	count := 0
	if value := gjson.GetBytes(body, "video_count"); value.Exists() {
		if value.Type != gjson.Number || value.Float() != float64(value.Int()) || value.Int() < 1 || value.Int() > 4 {
			return "", nil, "", errors.New("kling video_count must be a whole number from 1 to 4")
		}
		if int(value.Int()) > max(1, caps.MaxOutputs) {
			return "", nil, "", fmt.Errorf("video_count is not supported by %s", model)
		}
		if caps.MaxOutputs > 0 && value.Int() > 1 {
			count = int(value.Int())
		}
	}
	if gjson.GetBytes(body, "video_mode").Exists() || gjson.GetBytes(body, "reference_images").Exists() || gjson.GetBytes(body, "reference_media").Exists() {
		// Advanced references use the additive extension on the traditional route.
		// Its image task family also accepts media-only Omni references.
		endpoint := KlingEndpointImage2Video
		if VideoStudioRequestMode(body) == "t2v" {
			endpoint = KlingEndpointText2Video
		}
		payload := map[string]any{"model_name": model, "prompt": prompt, "duration": strconv.Itoa(KlingRequestDurationSeconds(body)), "mode": "std"}
		for _, field := range []string{"hdr", "video_mode", "reference_images", "reference_media", "keep_original_sound", "prefer_multi_shots", "resolution", "sound", "negative_prompt", "cfg_scale", "mode", "aspect_ratio"} {
			if value := gjson.GetBytes(body, field); value.Exists() {
				payload[field] = value.Value()
			}
		}
		if !gjson.GetBytes(body, "resolution").Exists() {
			payload["resolution"] = VideoStudioCapabilities(model)[VideoStudioRequestMode(body)].DefaultResolution
		}
		if count > 0 {
			payload["video_count"] = count
		}
		out, err := json.Marshal(payload)
		return endpoint, out, model, err
	}
	ratio := strings.TrimSpace(gjson.GetBytes(body, "aspect_ratio").String())
	aspect := ratio
	switch aspect {
	case "16:9", "9:16", "1:1", "21:9", "4:3", "3:4":
	case "auto":
		// Only models that list auto may choose their own ratio.
		if !slices.Contains(caps.Ratios, "auto") {
			aspect = "16:9"
		}
	default:
		aspect = "16:9"
	}
	payload := map[string]any{
		"model_name": model, "prompt": prompt, "mode": "std",
		"duration": strconv.Itoa(KlingRequestDurationSeconds(body)), "aspect_ratio": aspect,
	}
	// The native 4.0 routes have no sound switch. A request that sets sound
	// takes the legacy route, which accepts it and warns, as for Kling 4.5,
	// that 4.0 audio cannot be silenced.
	native4 := model == "kling-4.0" && !gjson.GetBytes(body, "sound").Exists()
	endpoint := KlingEndpointText2Video
	if native4 {
		endpoint = KlingEndpointKling4Text
	}
	image := gjson.GetBytes(body, "image")
	if image.IsObject() {
		image = image.Get("url")
	}
	firstFrame := ""
	if value := strings.TrimSpace(image.String()); value != "" && image.Type == gjson.String {
		firstFrame = value
		payload["image"] = value
		// The first frame sets the ratio unless the model accepts a chosen one.
		// A model that also accepts auto keeps the frame's ratio when none is sent.
		if caps, known := VideoStudioCapabilities(model)["i2v"]; known && (len(caps.Ratios) == 0 || ratio == "" && slices.Contains(caps.Ratios, "auto")) {
			delete(payload, "aspect_ratio")
		}
		endpoint = KlingEndpointImage2Video
		if native4 {
			endpoint = KlingEndpointKling4Image
		}
	}
	// Only an actual first frame can stand in for the prompt.
	if prompt == "" && firstFrame == "" {
		return "", nil, "", errors.New("a Kling video model and prompt are required")
	}
	tailFrame := ""
	if tail := gjson.GetBytes(body, "image_tail"); tail.Exists() && tail.Type != gjson.Null {
		// Never accept and then drop a last frame from a billed request.
		if tailFrame = videoFrameURL(tail); firstFrame == "" || tailFrame == "" {
			return "", nil, "", errors.New("image_tail requires image and a last-frame image")
		}
		if caps, known := VideoStudioCapabilities(model)["i2v"]; known && (caps.References == nil || !slices.Contains(caps.References.ImageSlots, "tail_image")) {
			return "", nil, "", fmt.Errorf("image_tail is not supported by %s", model)
		}
		payload["image_tail"] = tailFrame
	}
	var kling4Settings map[string]any
	if native4 {
		kling4Settings = map[string]any{"duration": KlingRequestDurationSeconds(body), "aspect_ratio": aspect}
		payload = map[string]any{
			"prompt":   prompt,
			"settings": kling4Settings,
			"options":  map[string]any{},
		}
		if endpoint == KlingEndpointKling4Image {
			contents := []map[string]string{{"type": "first_frame", "url": image.String()}}
			if tailFrame != "" {
				contents = append(contents, map[string]string{"type": "last_frame", "url": tailFrame})
			}
			payload["contents"] = contents
			delete(kling4Settings, "aspect_ratio")
		}
		if count > 0 {
			kling4Settings["n"] = count
		}
	} else if count > 0 {
		payload["video_count"] = count
	}
	if resolution := gjson.GetBytes(body, "resolution"); resolution.Exists() {
		preview480 := VideoCapabilityModelID(model) == "kling-video-v4-5-preview" && resolution.String() == "480p"
		if resolution.Type != gjson.String || (!preview480 && resolution.String() != "720p" && resolution.String() != "1080p" && resolution.String() != "4k") {
			return "", nil, "", errors.New("unsupported Kling resolution")
		}
		if native4 {
			kling4Settings["resolution"] = resolution.String()
		} else {
			payload["resolution"] = resolution.String()
		}
	}
	if hdr := gjson.GetBytes(body, "hdr"); hdr.Exists() {
		if hdr.String() != "hdr" || VideoCapabilityModelID(model) != "kling-video-v4-0" {
			return "", nil, "", errors.New("HDR requires Kling 4.0")
		}
		if native4 {
			kling4Settings["dynamic_range"] = "hdr"
		} else {
			payload["hdr"] = "hdr"
		}
	}
	for _, field := range []string{"mode", "sound", "negative_prompt", "cfg_scale"} {
		value := gjson.GetBytes(body, field)
		if !value.Exists() {
			continue
		}
		if native4 {
			return "", nil, "", fmt.Errorf("kling 4.0 dedicated API does not support %s", field)
		}
		switch field {
		case "mode":
			if value.Type != gjson.String || (value.String() != "std" && value.String() != "pro") {
				return "", nil, "", errors.New("kling mode must be std or pro")
			}
		case "sound":
			if value.Type != gjson.String || (value.String() != "on" && value.String() != "off") {
				return "", nil, "", errors.New("kling sound must be on or off")
			}
		case "negative_prompt":
			if value.Type != gjson.String || len([]rune(value.String())) > 2500 {
				return "", nil, "", errors.New("kling negative_prompt must be a string of at most 2500 characters")
			}
		case "cfg_scale":
			if value.Type != gjson.Number || value.Float() < 0 || value.Float() > 1 {
				return "", nil, "", errors.New("kling cfg_scale must be a number between 0 and 1")
			}
			payload[field] = value.Float()
			continue
		}
		payload[field] = value.String()
	}
	if !gjson.GetBytes(body, "resolution").Exists() {
		generationMode := "t2v"
		if endpoint == KlingEndpointImage2Video || endpoint == KlingEndpointKling4Image {
			generationMode = "i2v"
		}
		if resolution := VideoStudioCapabilities(model)[generationMode].DefaultResolution; resolution != "" {
			if native4 {
				kling4Settings["resolution"] = resolution
			} else {
				payload["resolution"] = resolution
			}
		}
	}
	out, err := json.Marshal(payload)
	return endpoint, out, model, err
}

// The opaque workbench id carries the query family across polls and restarts;
// the native task id remains the account-binding and billing key.
func KlingStudioTaskID(endpoint KlingEndpoint, taskID string) string {
	switch endpoint {
	case KlingEndpointKling4Text, KlingEndpointKling4Image, KlingEndpointQueryKling4:
		return "kling4:" + taskID
	case KlingEndpointMotion, KlingEndpointQueryMotion:
		return "klingmotion:" + taskID
	case KlingEndpointDraftToVideo, KlingEndpointQueryDraftToVideo:
		return "klingdraft:" + taskID
	case KlingEndpointImage2Video, KlingEndpointQueryImage:
		return "klingi2v:" + taskID
	default:
		return taskID
	}
}

func ParseKlingStudioTaskID(id string) (KlingEndpoint, string, error) {
	endpoint := KlingEndpointQueryVideo
	if strings.HasPrefix(id, "kling4:") {
		endpoint, id = KlingEndpointQueryKling4, strings.TrimPrefix(id, "kling4:")
	} else if strings.HasPrefix(id, "klingmotion:") {
		endpoint, id = KlingEndpointQueryMotion, strings.TrimPrefix(id, "klingmotion:")
	} else if strings.HasPrefix(id, "klingdraft:") {
		endpoint, id = KlingEndpointQueryDraftToVideo, strings.TrimPrefix(id, "klingdraft:")
	} else if strings.HasPrefix(id, "klingi2v:") {
		endpoint, id = KlingEndpointQueryImage, strings.TrimPrefix(id, "klingi2v:")
	}
	if id == "" || strings.ContainsAny(id, "/\\?#&:% \t\r\n") || id == "." || id == ".." {
		return "", "", errors.New("invalid Kling task id")
	}
	return endpoint, id, nil
}

func KlingStudioResponse(endpoint KlingEndpoint, result *KlingTaskResult) gin.H {
	status, progress := "pending", 0
	switch NormalizeKlingStatus(result.Status) {
	case "processing":
		status, progress = "processing", 50
	case "succeed":
		status, progress = "completed", 100
	case "failed":
		status = "failed"
	case "submission_unknown":
		status = "submission_unknown"
	case "submitted", "pending", "queued", "waiting", "created", "accepted":
		status = "pending"
	default:
		if klingIsQuery(endpoint) {
			status = "unknown"
		}
	}
	out := gin.H{"id": KlingStudioTaskID(endpoint, result.TaskID), "status": status, "progress": progress}
	if status == "failed" || status == "submission_unknown" {
		out["error"] = gin.H{"message": firstNonEmpty(result.Message, "Kling video generation failed")}
	}
	task := gjson.ParseBytes(result.RawTask)
	// Relay notices, such as audio that cannot be silenced or fewer outputs
	// than requested, must reach callers that never see the native body.
	warnings := []string{}
	for _, warning := range task.Get("warnings").Array() {
		if text := strings.TrimSpace(warning.String()); warning.Type == gjson.String && text != "" {
			warnings = append(warnings, text)
		}
	}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	if status == "completed" {
		// Every billed output is listed; content takes ?index=N for each one.
		outputs := []gin.H{}
		for index, video := range klingTaskVideos(task) {
			output := gin.H{"index": index}
			if id := strings.TrimSpace(video.Get("id").String()); id != "" {
				output["id"] = id
			}
			if duration := video.Get("duration"); duration.Exists() {
				output["duration"] = duration.Value()
			}
			// A 480p 4.5 draft can be upgraded until this Unix millisecond time.
			if expires := video.Get("expires_at"); expires.Type == gjson.Number {
				output["expires_at"] = expires.Int()
			}
			outputs = append(outputs, output)
		}
		if len(outputs) > 0 {
			out["outputs"] = outputs
		}
	}
	return out
}

// klingTaskVideos lists a task's outputs in upstream order for both the
// traditional task_result.videos[] and the 4.0 outputs[] shapes.
func klingTaskVideos(task gjson.Result) []gjson.Result {
	if outputs := task.Get("outputs"); outputs.IsArray() {
		return outputs.Array()
	}
	return task.Get("task_result.videos").Array()
}

// Use the same public-IP-pinned transport as Grok's public content proxy. CDN
// requests carry no account credentials, client cookies, or header overrides.
var klingMediaContentClient = grokMediaPublicVideoClient

func (s *OpenAIGatewayService) ForwardKlingStudioContent(ctx context.Context, c *gin.Context, result *KlingTaskResult) error {
	if result == nil || NormalizeKlingStatus(result.Status) != "succeed" || result.URL == "" {
		return &KlingUpstreamError{StatusCode: http.StatusConflict, Message: "Kling task content is not ready"}
	}
	contentURL := result.URL
	if c != nil && c.Request != nil {
		if raw, ok := c.GetQuery("index"); ok {
			videos := klingTaskVideos(gjson.ParseBytes(result.RawTask))
			index, err := strconv.Atoi(raw)
			if err != nil || index < 0 || index >= len(videos) || strings.TrimSpace(videos[index].Get("url").String()) == "" {
				return &KlingUpstreamError{StatusCode: http.StatusNotFound, Message: "Kling task output not found"}
			}
			contentURL = strings.TrimSpace(videos[index].Get("url").String())
		}
	}
	status, _ := json.Marshal(map[string]string{"status": "completed", "video_url": contentURL})
	contentURL, err := grokMediaPublicVideoContentURL(status, result.TaskID)
	if err != nil || contentURL == "" {
		return errors.New("kling task returned an unsupported content URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, contentURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "*/*")
	if value := c.GetHeader("Range"); value != "" {
		req.Header.Set("Range", value)
	}
	resp, err := klingMediaContentClient.Do(req)
	if err != nil {
		return fmt.Errorf("kling content download failed: %s", sanitizeStreamError(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		return fmt.Errorf("kling content download returned status %d", resp.StatusCode)
	}
	return writeGrokMediaContentResponse(c, resp)
}
