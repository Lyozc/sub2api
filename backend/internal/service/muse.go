package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func validateMediaRelayAccount(account *Account) error {
	if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetCredential("api_key")) == "" {
		return fmt.Errorf("%s requires an API key", account.Platform)
	}
	u, err := url.Parse(strings.TrimSpace(account.GetCredential("base_url")))
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/admin") {
		return fmt.Errorf("%s requires an API base URL, not the admin page", account.Platform)
	}
	if account.GetAPIProtocol() != APIProtocolChatCompletions {
		return fmt.Errorf("%s requires Chat Completions", account.Platform)
	}
	return nil
}

func DefaultMuseModelIDs() []string { return []string{"muse-spark", "muse-image", "muse-video"} }

func IsMuseModel(model string) bool {
	switch model {
	case "muse-spark", "muse-image", "muse-image-2.0", "muse-video", "muse-video-2.0":
		return true
	}
	return false
}

// Called only for unmapped accounts on a group catalog cache miss.
func (s *GatewayService) museModels(ctx context.Context, a *Account) []string {
	if s.httpUpstream == nil || s.cfg == nil || ctx.Err() != nil {
		return DefaultMuseModelIDs()
	}
	v, err, _ := s.museCatalogSF.Do(fmt.Sprint(a.ID), func() (any, error) {
		req, err := buildOpenAIAPIKeyModelsRequest(WithHTTPUpstreamRedirectsDisabled(ctx), a, s.validateUpstreamBaseURL)
		if err != nil {
			return nil, err
		}
		resp, err := s.httpUpstream.Do(req, upstreamModelsProxyURL(a), a.ID, a.Concurrency)
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("unexpected Muse catalog HTTP status %d", resp.StatusCode)
		}
		limit := resolveModelsListReadLimit(s.cfg)
		data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || int64(len(data)) > limit {
			return nil, fmt.Errorf("invalid Muse model catalog")
		}
		ids, err := extractUpstreamModelIDs(data)
		if err != nil {
			return nil, err
		}
		return slices.DeleteFunc(ids, func(id string) bool { return !IsMuseModel(id) }), nil
	})
	ids, ok := v.([]string)
	if err != nil || !ok {
		return DefaultMuseModelIDs()
	}
	return ids
}

func MuseModelsList(ids []string) []map[string]string {
	models := make([]map[string]string, 0, len(ids))
	for _, id := range ids {
		models = append(models, map[string]string{"id": id, "object": "model", "owned_by": "muse"})
	}
	return models
}

// Isolate task IDs from other providers sharing the same binding and billing store.
const MuseTaskPrefix = "muse_"

var museTaskIDPattern = regexp.MustCompile("^[a-zA-Z0-9_-]{1,96}$")

func musePayload(endpoint GrokMediaEndpoint, model string, info GrokMediaRequestInfo, raw []byte) (string, []byte, error) {
	invalid := func(reason string) (string, []byte, error) {
		return "", nil, &GrokMediaInputValidationError{Reason: reason}
	}
	if info.Prompt == "" || !IsMuseModel(model) {
		return invalid("Muse requires a supported model and a prompt")
	}
	if info.MaskUpload != nil || info.MaskImageURL != "" {
		return invalid("Muse does not support masks")
	}
	payload := gin.H{"model": model, "prompt": info.Prompt}
	if info.Size != "" {
		payload["size"] = info.Size
	}
	if info.AspectRatio != "" {
		payload["aspect_ratio"] = info.AspectRatio
	}
	refs := slices.Clone(info.InputImageURLs)
	for _, upload := range info.Uploads {
		ref, err := openAIImageUploadToDataURL(upload)
		if err != nil {
			return invalid("invalid Muse reference image")
		}
		refs = append(refs, ref)
	}
	if len(refs) > 8 {
		return invalid("Muse accepts at most eight image references")
	}
	for _, ref := range refs {
		if !strings.HasPrefix(ref, "data:image/") || !strings.Contains(ref, ";base64,") {
			return invalid("Muse references must be uploaded as inline images")
		}
	}
	if len(refs) > 0 {
		payload["images"] = refs
	}
	var path string
	switch endpoint {
	case GrokMediaEndpointImagesGenerations, GrokMediaEndpointImagesEdits:
		if !strings.HasPrefix(model, "muse-image") || info.N != 1 {
			return invalid("Muse requires an image model and n=1")
		}
		if endpoint == GrokMediaEndpointImagesEdits && len(refs) == 0 {
			return invalid("Muse image edits require a reference image")
		}
		path = "/v1/images/generations"
		payload["response_format"] = "b64_json"
	case GrokMediaEndpointVideosGenerations:
		if !strings.HasPrefix(model, "muse-video") || !gjson.ValidBytes(raw) {
			return invalid("Muse requires a video model and JSON input")
		}
		validationBody, err := sjson.SetBytes(raw, "model", model)
		if err != nil {
			return invalid("invalid Muse video JSON")
		}
		if !gjson.GetBytes(raw, "duration").Exists() {
			validationBody, err = sjson.SetBytes(validationBody, "duration", info.DurationSeconds)
		}
		if err != nil {
			return invalid("invalid Muse duration")
		}
		if err := ValidateVideoStudioRequest(validationBody); err != nil {
			return invalid(err.Error())
		}
		path = "/v1/videos"
		payload["duration"] = info.DurationSeconds
		payload["resolution"] = info.Resolution
	default:
		return invalid("unsupported Muse endpoint")
	}
	body, err := json.Marshal(payload)
	return path, body, err
}

func museVideoStatus(body []byte, id, proxyURL string) (gin.H, bool, error) {
	rawID := strings.TrimPrefix(id, MuseTaskPrefix)
	if got := extractGrokMediaVideoRequestID(body); got != "" && got != rawID {
		return nil, false, fmt.Errorf("unexpected Muse task ID")
	}
	out := gin.H{"id": id, "request_id": id, "progress": min(100, max(0, int(gjson.GetBytes(body, "progress").Int())))}
	switch strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "status").String())) {
	case "completed", "done", "succeeded", "success":
		if strings.TrimSpace(firstNonEmpty(gjson.GetBytes(body, "video.url").String(), gjson.GetBytes(body, "result.url").String(), gjson.GetBytes(body, "url").String())) == "" {
			return nil, false, fmt.Errorf("missing Muse video output")
		}
		out["status"] = "completed"
		out["progress"] = 100
		out["video"] = gin.H{"url": proxyURL}
		out["url"] = proxyURL
		out["result"] = gin.H{"url": proxyURL}
		return out, true, nil
	case "failed", "failure", "cancelled", "canceled", "expired", "error", "rejected", "denied", "blocked", "moderated", "aborted":
		out["status"] = "failed"
		out["error"] = gin.H{"message": "Muse video generation failed"}
	case "pending", "queued", "processing", "running", "in_progress":
		out["status"] = "processing"
	default:
		return nil, false, fmt.Errorf("unknown Muse video state")
	}
	return out, false, nil
}

func (s *OpenAIGatewayService) ForwardMuseMedia(ctx context.Context, c *gin.Context, account *Account, endpoint GrokMediaEndpoint, id string, info GrokMediaRequestInfo, raw []byte) (*OpenAIForwardResult, error) {
	started := time.Now()
	if account.Platform != PlatformMuse || account.Type != AccountTypeAPIKey || account.GetOpenAIProtocolAPIKey() == "" {
		return nil, fmt.Errorf("invalid Muse account")
	}
	base, err := s.validateUpstreamBaseURL(account.GetOpenAIBaseURL())
	if err != nil {
		return nil, err
	}
	result := &OpenAIForwardResult{Model: info.Model, BillingModel: info.Model}
	var path string
	var data []byte
	method := http.MethodPost
	if endpoint.IsVideoLookupRequest() {
		upstreamID, ok := strings.CutPrefix(id, MuseTaskPrefix)
		if !ok || !museTaskIDPattern.MatchString(upstreamID) {
			return nil, &GrokMediaInputValidationError{Reason: "invalid Muse task ID"}
		}
		method = http.MethodGet
		path = "/v1/videos/" + upstreamID
		if endpoint == GrokMediaEndpointVideoContent {
			path += "/content"
		}
		result.ResponseID = id
	} else {
		if endpoint == GrokMediaEndpointVideosGenerations {
			if !gjson.GetBytes(raw, "duration").Exists() {
				info.DurationSeconds = 6
			}
			if gjson.GetBytes(raw, "resolution").String() == "" {
				info.Resolution = "720p"
			}
		}
		result.UpstreamModel = account.GetMappedModel(info.Model)
		path, data, err = musePayload(endpoint, result.UpstreamModel, info, raw)
		if err != nil {
			return nil, err
		}
		SetOpsUpstreamModel(c, result.UpstreamModel)
	}
	req, err := http.NewRequestWithContext(WithHTTPUpstreamRedirectsDisabled(ctx), method, buildOpenAIEndpointURL(base, path), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+account.GetOpenAIProtocolAPIKey())
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	if v := c.GetHeader("Range"); endpoint == GrokMediaEndpointVideoContent && v != "" {
		req.Header.Set("Range", v)
	}
	account.ApplyHeaderOverrides(req.Context(), req.Header)
	proxy := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxy = account.Proxy.URL()
	}
	resp, err := s.httpUpstream.Do(req, proxy, account.ID, account.Concurrency)
	SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, time.Since(started).Milliseconds())
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == 400 || resp.StatusCode == 422 {
			return nil, &GrokMediaInputValidationError{Reason: "Muse rejected the generation parameters"}
		}
		if resp.StatusCode == http.StatusTooManyRequests || (method == http.MethodGet && resp.StatusCode == 404) {
			c.JSON(resp.StatusCode, gin.H{"error": gin.H{"message": "Muse request unavailable"}})
		}
		return nil, fmt.Errorf("unexpected Muse upstream HTTP status %d", resp.StatusCode)
	}
	result.RequestID = resp.Header.Get("X-Request-ID")
	result.Duration = time.Since(started)
	if endpoint == GrokMediaEndpointVideoContent {
		if err := validateGrokMediaPublicVideoResponse(resp); err != nil {
			return nil, err
		}
		if resp.ContentLength == 0 {
			return nil, fmt.Errorf("empty Muse video")
		}
		c.Header("Cache-Control", "private, no-store")
		if err := writeGrokMediaContentResponse(c, resp); err != nil {
			return nil, err
		}
		result.VideoCount = 1
		return result, nil
	}
	body, err := ReadUpstreamResponseBody(resp.Body, s.cfg, c, openAITooLargeError)
	if err != nil {
		return nil, err
	}
	if !gjson.ValidBytes(body) {
		return nil, fmt.Errorf("invalid Muse response")
	}
	switch endpoint {
	case GrokMediaEndpointVideosGenerations:
		task := extractGrokMediaVideoRequestID(body)
		if !museTaskIDPattern.MatchString(task) {
			return nil, fmt.Errorf("invalid Muse task receipt")
		}
		result.ResponseID = MuseTaskPrefix + task
		result.VideoDurationSeconds = info.DurationSeconds
		result.VideoResolution = info.Resolution
		// The handler releases the receipt only after persisting ownership and pricing.
	case GrokMediaEndpointVideoStatus:
		status, done, err := museVideoStatus(body, id, grokMediaContentProxyURL(c, id))
		if err != nil {
			return nil, err
		}
		if done {
			result.VideoCount = 1
			// Only trust explicit output metadata in seconds. A request echo
			// or an out-of-range value must not replace the accepted quote.
			for _, path := range []string{"video.duration", "result.duration"} {
				if d := gjson.GetBytes(body, path); d.Type == gjson.Number && d.Int() > 0 && d.Int() <= 30 && float64(d.Int()) == d.Float() {
					result.VideoDurationSeconds = int(d.Int())
					break
				}
			}
		}
		c.JSON(http.StatusOK, status)
	default:
		image := gjson.GetBytes(body, "data.0.b64_json").String()
		if image == "" {
			return nil, fmt.Errorf("no image returned by Muse")
		}
		result.ImageEndpoint = true
		result.ImageCount = 1
		result.ImageSize = info.SizeTier
		result.ImageInputSize = info.Size
		c.JSON(http.StatusOK, gin.H{"created": time.Now().Unix(), "data": []gin.H{{"b64_json": image}}})
	}
	return result, nil
}
