package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// KlingEndpoint identifies one official-compatible Kling operation.
type KlingEndpoint string

type klingSubmissionKeyContext struct{}
type klingCallerContext struct{}

// The handler derives the caller from the authenticated group, key and user.
func WithKlingCaller(ctx context.Context, caller string) context.Context {
	return context.WithValue(ctx, klingCallerContext{}, caller)
}

// WithKlingSubmissionKey carries the gateway-scoped key to the local relay.
// It intentionally keeps the compatible synchronous acknowledgement protocol.
func WithKlingSubmissionKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, klingSubmissionKeyContext{}, key)
}

const (
	KlingEndpointImage4Generation     KlingEndpoint = "kling4_image_generation"
	KlingEndpointFlashText            KlingEndpoint = "flash_text"
	KlingEndpointFlashImage           KlingEndpoint = "flash_image"
	KlingEndpointFlashOmni            KlingEndpoint = "flash_omni"
	KlingEndpointMotion               KlingEndpoint = "motion_control"
	KlingEndpointQueryMotion          KlingEndpoint = "query_motion"
	KlingEndpointElements             KlingEndpoint = "elements"
	KlingEndpointText2Video           KlingEndpoint = "text2video"
	KlingEndpointImage2Video          KlingEndpoint = "image2video"
	KlingEndpointImageEdit            KlingEndpoint = "image_edit"
	KlingEndpointQueryImageTask       KlingEndpoint = "query_image_task"
	KlingEndpointImagesGeneration     KlingEndpoint = "images_generation"
	KlingEndpointKling4Text           KlingEndpoint = "kling4_text"
	KlingEndpointKling4Image          KlingEndpoint = "kling4_image"
	KlingEndpointKling4Omni           KlingEndpoint = "kling4_omni"
	KlingEndpointQueryVideo           KlingEndpoint = "query_video"
	KlingEndpointQueryImage           KlingEndpoint = "query_image"
	KlingEndpointQueryImageGeneration KlingEndpoint = "query_image_generation"
	KlingEndpointQueryKling4          KlingEndpoint = "query_kling4"
	KlingEndpointKling45Text          KlingEndpoint = "kling45_text"
	KlingEndpointKling45Image         KlingEndpoint = "kling45_image"
	KlingEndpointKling45Draft         KlingEndpoint = "kling45_draft"
	KlingEndpointDraftToVideo         KlingEndpoint = "draft_to_video"
	KlingEndpointQueryDraftToVideo    KlingEndpoint = "query_draft_to_video"
	// KlingEndpointQueryVideoTask reads any video task. The relay uses it to
	// find the duration of a draft before upgrading it.
	KlingEndpointQueryVideoTask KlingEndpoint = "query_video_task"
)

// KlingModel45 is the billing and catalog id of every Kling 4.5 alias.
const KlingModel45 = "kling-v4-5-preview"

// Submission states that video2api reports with a task Kling accepted, or may
// have accepted. Both tasks exist upstream; an accepted one is charged.
const (
	KlingSubmissionAccepted = "accepted"
	KlingSubmissionUnknown  = "submission_unknown"
)

const KlingEndpointImagesGenerations = KlingEndpointImagesGeneration

// DefaultKlingModelIDs is the stable model catalog exposed to admin model
// selectors when kling-multi does not provide a models endpoint.
func DefaultKlingModelIDs() []string {
	// Matches what kling-multi actually accepts: legacy 1.x-2.1 versions were
	// dropped by the web upstream. CLI-only models use their relay IDs.
	return []string{
		"kling-v4", "kling-v4-flash", "kling-v4-5-preview", "kling-v3-omni", "kling-v3", "kling-v3-turbo", "kling-v2-6", "kling-v2-5-turbo",
		"kling-o1", "kolors-v2-1", "kolors-v3", "kling-image-o1", "kling-image-v4_0", "kling-image-v3_0", "gemini-3.1-flash-image", "gemini-3-pro-image", "gpt-image-2", "gpt-image-2.5",
	}
}

// NormalizeKlingStatus keeps the upstream distinction between traditional
// succeed and Kling 4.0 succeeded while exposing a common internal state.
func NormalizeKlingStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "submitted":
		return "submitted"
	case "processing", "running":
		return "processing"
	case "succeed", "succeeded", "completed", "success":
		return "succeed"
	case "failed", "failure", "error", "cancelled", "canceled", "expired", "rejected", "denied", "blocked", "moderated", "aborted":
		return "failed"
	default:
		return strings.TrimSpace(status)
	}
}

// KlingTaskResult is the normalized subset used for scheduling and billing.
type KlingTaskResult struct {
	TaskID          string
	RawTask         json.RawMessage // Original task data (a 4.0 lookup item or the traditional data object), including all outputs.
	Status          string
	Message         string
	URL             string
	ImageCount      int
	VideoCount      int
	DurationSeconds int
}

// KlingUpstreamError preserves the official code/message while exposing the
// HTTP status expected by OpenAI-compatible clients.
type KlingUpstreamError struct {
	Code       int
	Message    string
	StatusCode int
	Body       []byte
}

func (e *KlingUpstreamError) Error() string {
	if e == nil {
		return "kling upstream error"
	}
	return fmt.Sprintf("kling upstream code %d: %s", e.Code, e.Message)
}

// SubmissionReceipt returns the submission_id, task_id and submission_state
// that video2api puts in the data object of a submit error, or nil.
func (e *KlingUpstreamError) SubmissionReceipt() map[string]string {
	if e == nil {
		return nil
	}
	data := gjson.GetBytes(e.Body, "data")
	if !data.IsObject() {
		return nil
	}
	receipt := make(map[string]string, 3)
	for _, name := range []string{"submission_id", "task_id", "submission_state"} {
		if value := strings.TrimSpace(data.Get(name).String()); value != "" {
			receipt[name] = value
		}
	}
	if len(receipt) == 0 {
		return nil
	}
	return receipt
}

// SubmissionTaskID returns the task id of a submission that Kling accepted or
// may have accepted. It is empty for rejections, which sent nothing to Kling.
func (e *KlingUpstreamError) SubmissionTaskID() string {
	receipt := e.SubmissionReceipt()
	switch receipt["submission_state"] {
	case KlingSubmissionAccepted, KlingSubmissionUnknown:
		return receipt["task_id"]
	default:
		return ""
	}
}

// KlingErrorHTTPStatus maps the official error table to an HTTP response.
func KlingErrorHTTPStatus(code int) int {
	switch code {
	case 1000, 1001, 1002, 1004:
		return http.StatusUnauthorized
	case 1201:
		return http.StatusBadRequest
	case 1203:
		return http.StatusNotFound
	case 1102:
		return http.StatusPaymentRequired
	case 1103:
		return http.StatusForbidden
	case 1302:
		return http.StatusTooManyRequests
	case 5000, 5001, 5002:
		return http.StatusBadGateway
	default:
		if code >= 5000 {
			return http.StatusBadGateway
		}
		return http.StatusBadRequest
	}
}

// BuildKlingJWT creates the per-request HS256 token required by kling-multi.
func BuildKlingJWT(accessKey, secretKey string, now time.Time) (string, error) {
	accessKey, secretKey = strings.TrimSpace(accessKey), strings.TrimSpace(secretKey)
	if accessKey == "" || secretKey == "" {
		return "", errors.New("kling access key and secret key are required")
	}
	if now.IsZero() {
		now = time.Now()
	}
	claims := jwt.MapClaims{"iss": accessKey, "exp": now.Add(30 * time.Minute).Unix(), "nbf": now.Add(-5 * time.Second).Unix()}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secretKey))
}

// ParseKlingTaskResult parses both traditional data.task_status responses and
// the Kling 4.0 data[]/outputs[] response shape.
func ParseKlingTaskResult(body []byte, endpoint KlingEndpoint) KlingTaskResult {
	var out KlingTaskResult
	data := gjson.GetBytes(body, "data")
	if endpoint == KlingEndpointQueryKling4 || data.IsArray() {
		if data.IsArray() {
			data = data.Get("0")
		}
		out.RawTask = json.RawMessage(data.Raw)
		out.TaskID = strings.TrimSpace(data.Get("id").String())
		out.Status = NormalizeKlingStatus(data.Get("status").String())
		out.Message = strings.TrimSpace(data.Get("message").String())
		if output := data.Get("outputs.0"); output.Exists() {
			out.URL = strings.TrimSpace(output.Get("url").String())
			if strings.EqualFold(output.Get("type").String(), "video") {
				out.VideoCount = 1
				out.DurationSeconds = int(output.Get("duration").Int())
			} else if out.URL != "" {
				out.ImageCount = 1
			}
		}
		return out
	}
	out.TaskID = strings.TrimSpace(data.Get("task_id").String())
	// Studio replies and draft lookups read warnings, durations and every output from the original task data.
	out.RawTask = json.RawMessage(data.Raw)
	out.Status = NormalizeKlingStatus(data.Get("task_status").String())
	out.Message = strings.TrimSpace(data.Get("task_status_msg").String())
	if out.Status == "" {
		out.Status = strings.TrimSpace(data.Get("status").String())
	}
	if video := data.Get("task_result.videos.0.url"); video.Exists() {
		out.URL, out.VideoCount = strings.TrimSpace(video.String()), 1
		out.DurationSeconds = int(data.Get("task_result.videos.0.duration").Int())
	}
	if image := data.Get("task_result.images.0.url"); image.Exists() {
		out.URL, out.ImageCount = strings.TrimSpace(image.String()), 1
	}
	return out
}

func klingPath(endpoint KlingEndpoint, taskID string) string {
	taskID = strings.TrimSpace(taskID)
	switch endpoint {
	case KlingEndpointMotion:
		return "/v1/videos/motion-control"
	case KlingEndpointQueryMotion:
		return "/v1/videos/motion-control/" + url.PathEscape(taskID)
	case KlingEndpointElements:
		if taskID != "" {
			return "/v1/elements/" + url.PathEscape(taskID)
		}
		return "/v1/elements"
	case KlingEndpointText2Video, KlingEndpointQueryVideo:
		if endpoint == KlingEndpointQueryVideo {
			return "/v1/videos/text2video/" + url.PathEscape(taskID)
		}
		return "/v1/videos/text2video"
	case KlingEndpointImage2Video, KlingEndpointQueryImage:
		if endpoint == KlingEndpointQueryImage {
			return "/v1/videos/image2video/" + url.PathEscape(taskID)
		}
		return "/v1/videos/image2video"
	case KlingEndpointImageEdit:
		return "/v1/images/image2image"
	case KlingEndpointQueryImageTask:
		return "/v1/images/" + url.PathEscape(taskID)
	case KlingEndpointImagesGeneration:
		return "/v1/images/generations"
	case KlingEndpointQueryImageGeneration:
		return "/v1/images/generations/" + url.PathEscape(taskID)
	case KlingEndpointImage4Generation:
		return "/image-generation/kling-4.0"
	case KlingEndpointFlashText:
		return "/text-to-video/kling-4.0-flash"
	case KlingEndpointFlashImage:
		return "/image-to-video/kling-4.0-flash"
	case KlingEndpointFlashOmni:
		return "/omni-video/kling-4.0-flash"
	case KlingEndpointKling4Text:
		return "/text-to-video/kling-4.0"
	case KlingEndpointKling4Image:
		return "/image-to-video/kling-4.0"
	case KlingEndpointKling4Omni:
		return "/omni-video/kling-4.0"
	case KlingEndpointKling45Text:
		return "/text-to-video/kling-4.5-preview"
	case KlingEndpointKling45Image:
		return "/image-to-video/kling-4.5-preview"
	case KlingEndpointKling45Draft:
		return "/draft-to-video/kling-4.5-preview"
	case KlingEndpointDraftToVideo:
		return "/v1/videos/draft-to-video"
	case KlingEndpointQueryDraftToVideo:
		return "/v1/videos/draft-to-video/" + url.PathEscape(taskID)
	case KlingEndpointQueryVideoTask:
		return "/v1/videos/" + url.PathEscape(taskID)
	case KlingEndpointQueryKling4:
		return "/tasks?task_ids=" + url.QueryEscape(taskID)
	default:
		return ""
	}
}

func klingIsQuery(endpoint KlingEndpoint) bool {
	switch endpoint {
	case KlingEndpointQueryImageTask, KlingEndpointQueryMotion, KlingEndpointQueryVideo, KlingEndpointQueryImage, KlingEndpointQueryImageGeneration,
		KlingEndpointQueryKling4, KlingEndpointQueryDraftToVideo, KlingEndpointQueryVideoTask:
		return true
	default:
		return false
	}
}

// klingErrorHeaders are the upstream headers that still describe an error
// reply after the handler rewrites its body.
var klingErrorHeaders = []string{"Retry-After", "X-Kling-Submission-Id", "X-Idempotency-Replayed"}

// klingHopHeaders describe one HTTP message, not the payload. They must not be
// copied onto a body that sub2api writes itself.
var klingHopHeaders = map[string]bool{
	"Content-Length": true, "Connection": true, "Keep-Alive": true, "Transfer-Encoding": true,
	"Te": true, "Trailer": true, "Upgrade": true,
}

func copyKlingErrorHeaders(c *gin.Context, header http.Header) {
	if c == nil {
		return
	}
	for _, name := range klingErrorHeaders {
		if value := header.Get(name); value != "" {
			c.Header(name, value)
		}
	}
}

func copyKlingSuccessHeaders(c *gin.Context, header http.Header) {
	if c == nil {
		return
	}
	skip := make(map[string]bool)
	for _, value := range header.Values("Connection") {
		for _, name := range strings.Split(value, ",") {
			skip[http.CanonicalHeaderKey(strings.TrimSpace(name))] = true
		}
	}
	for key, values := range header {
		name := http.CanonicalHeaderKey(key)
		if klingHopHeaders[name] || skip[name] || strings.HasPrefix(name, "Proxy-") {
			continue
		}
		for _, value := range values {
			c.Header(key, value)
		}
	}
}

// KlingSubmissionContext detaches a submission from the client connection.
// video2api keeps a submission running after the caller leaves, and Kling
// charges for it, so the relay must wait for the answer to bind and bill the
// task. The deadline outlasts the upstream transport's response-header
// timeout (gateway.response_header_timeout, 300 s by default in
// repository/http_upstream.go), so the transport decides when video2api has
// stopped answering.
func (s *OpenAIGatewayService) KlingSubmissionContext(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := 300 * time.Second
	if s != nil && s.cfg != nil {
		if configured := time.Duration(s.cfg.Gateway.ResponseHeaderTimeout) * time.Second; configured > timeout {
			timeout = configured
		}
	}
	return context.WithTimeout(context.WithoutCancel(ctx), timeout+time.Minute)
}

func (s *OpenAIGatewayService) doKling(ctx context.Context, account *Account, method, path, contentType string, body io.Reader, size int64) (*http.Response, error) {
	if account == nil || !account.IsKling() {
		return nil, errors.New("kling account is required")
	}
	accessKey, secretKey := account.GetKlingAccessSecret()
	token, err := BuildKlingJWT(accessKey, secretKey, time.Now())
	if err != nil {
		return nil, err
	}
	baseURL := account.GetKlingBaseURL()
	if s != nil && s.cfg != nil {
		validated, validateErr := s.validateUpstreamBaseURL(baseURL)
		if validateErr != nil {
			return nil, validateErr
		}
		baseURL = strings.TrimRight(validated, "/")
	}
	req, err := http.NewRequestWithContext(WithHTTPUpstreamRedirectsDisabled(ctx), method, baseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.ContentLength = size
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost || method == http.MethodPatch {
		req.Header.Set("Content-Type", contentType)
		if key, ok := ctx.Value(klingSubmissionKeyContext{}).(string); ok && key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
	}
	account.ApplyHeaderOverrides(req.Context(), req.Header)
	// Never propagate caller-selected headers or account overrides as a tenant identity.
	req.Header.Del("X-Kling-Caller")
	req.Header.Del("X-Video2api-Caller")
	req.Header.Del("X-Caller-Id")
	if caller, ok := ctx.Value(klingCallerContext{}).(string); ok && caller != "" {
		req.Header.Set("X-Kling-Caller", caller)
	} else if strings.HasPrefix(path, "/v1/elements") {
		return nil, errors.New("missing Kling element caller")
	}
	req.Header.Del("X-Kling-Motion-Duration-Ms")
	if ms, ok := ctx.Value(klingMotionMS{}).(int64); ok && path == "/v1/videos/motion-control" {
		req.Header.Set("X-Kling-Motion-Duration-Ms", strconv.FormatInt(ms, 10))
	}
	if contentType != "" && method != http.MethodGet {
		req.Header.Set("Content-Type", contentType)
	}
	var resp *http.Response
	if s != nil && s.httpUpstream != nil {
		proxyURL := ""
		if account.ProxyID != nil && account.Proxy != nil {
			proxyURL = account.Proxy.URL()
		}
		resp, err = s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	} else {
		resp, err = http.DefaultClient.Do(req)
	}
	return resp, err
}

// ForwardKling forwards one request and writes the compatible upstream body to
// the client. It returns normalized task data for the caller's billing logic.
func (s *OpenAIGatewayService) ForwardKling(ctx context.Context, c *gin.Context, account *Account, endpoint KlingEndpoint, taskID string, body []byte) (*KlingTaskResult, error) {
	path := klingPath(endpoint, taskID)
	if path == "" {
		return nil, errors.New("unsupported kling endpoint")
	}
	method := http.MethodPost
	if endpoint == KlingEndpointElements && c != nil {
		method = c.Request.Method
	} else if klingIsQuery(endpoint) {
		method = http.MethodGet
	}
	resp, err := s.doKling(ctx, account, method, path, "application/json", bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	// The handler writes its own body for errors, so only the allowlisted
	// headers travel with them. Success bodies are written again by sub2api,
	// so the upstream message's length and hop-by-hop headers never do.
	if resp.StatusCode >= 400 {
		code := int(gjson.GetBytes(respBody, "code").Int())
		message := strings.TrimSpace(gjson.GetBytes(respBody, "message").String())
		if message == "" {
			message = resp.Status
		}
		if code == 0 {
			code = resp.StatusCode
		}
		copyKlingErrorHeaders(c, resp.Header)
		return nil, &KlingUpstreamError{Code: code, Message: message, StatusCode: KlingErrorHTTPStatus(code), Body: respBody}
	}
	if code := int(gjson.GetBytes(respBody, "code").Int()); code != 0 {
		message := strings.TrimSpace(gjson.GetBytes(respBody, "message").String())
		copyKlingErrorHeaders(c, resp.Header)
		return nil, &KlingUpstreamError{Code: code, Message: message, StatusCode: KlingErrorHTTPStatus(code), Body: respBody}
	}
	if endpoint != KlingEndpointElements && !klingIsQuery(endpoint) && strings.TrimSpace(gjson.GetBytes(respBody, "data.task_id").String()) == "" && strings.TrimSpace(gjson.GetBytes(respBody, "data.id").String()) == "" {
		copyKlingErrorHeaders(c, resp.Header)
		return nil, &KlingUpstreamError{Code: 1201, Message: "Kling response missing task id", StatusCode: http.StatusBadGateway, Body: respBody}
	}
	if c != nil {
		copyKlingSuccessHeaders(c, resp.Header)
		c.Data(resp.StatusCode, "application/json; charset=utf-8", respBody)
	}
	result := ParseKlingTaskResult(respBody, endpoint)
	if !klingIsQuery(endpoint) {
		if result.TaskID == "" {
			result.TaskID = strings.TrimSpace(gjson.GetBytes(respBody, "data.id").String())
		}
	}
	return &result, nil
}

// KlingRequestModel extracts model_name (and accepts OpenAI's model alias).
func KlingRequestModel(body []byte) string {
	model := strings.TrimSpace(gjson.GetBytes(body, "model_name").String())
	if model == "" {
		model = strings.TrimSpace(gjson.GetBytes(body, "model").String())
	}
	return model
}

// positiveKlingDuration validates seconds without coercing booleans or fractions.
func positiveKlingDuration(value gjson.Result) (int, bool) {
	if value.Type != gjson.String && value.Type != gjson.Number {
		return 0, false
	}
	text := value.String()
	if value.Type == gjson.Number {
		text = strconv.FormatFloat(value.Float(), 'f', -1, 64)
	}
	if text == "" {
		return 0, false
	}
	for _, digit := range text {
		if digit < '0' || digit > '9' {
			return 0, false
		}
	}
	seconds, err := strconv.ParseInt(text, 10, 64)
	if err != nil || seconds <= 0 || seconds > 9007199254740991 {
		return 0, false
	}
	return int(seconds), true
}

// KlingRequestDurationSeconds preserves requested seconds for forwarding and billing.
// Model-specific duration limits are validated by the upstream model declaration.
func KlingRequestDurationSeconds(body []byte) int {
	for _, path := range []string{"duration", "settings.duration"} {
		if seconds, ok := positiveKlingDuration(gjson.GetBytes(body, path)); ok {
			return seconds
		}
	}
	return 5
}

// KlingRequestResolution returns the requested video resolution tier
// ("480p"/"720p"/"1080p"/"4k"), or "" when the request leaves it to defaults.
// Unknown values are reported as "" so runtime billing falls back to the
// documented default tier instead of guessing.
func KlingRequestResolution(body []byte) string {
	for _, path := range []string{"resolution", "settings.resolution"} {
		value := strings.TrimSpace(gjson.GetBytes(body, path).String())
		if value == "" {
			continue
		}
		if tier, ok := LookupVideoBillingResolution(value); ok {
			return tier
		}
	}
	return ""
}

// KlingRequestMode reports the traditional std/pro quality switch; the Kling
// 4.0 protocol has no mode field and bills as std.
func KlingRequestMode(body []byte) string {
	if strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "mode").String()), "pro") {
		return "pro"
	}
	return "std"
}

// KlingBillingModel folds the pro quality switch into the billing model id so
// group VideoModelPrices can price std and pro separately (pro costs ~1.5x on
// Kling). Flash/omni variants are already distinct model ids. Only a model
// whose capability entry declares a pro mode gets the suffix here; a pro price
// configured for the caller's group is applied by KlingVideoBillingModel.
// Kling 4.5 has no std/pro mode, so every 4.5 alias bills as KlingModel45.
func KlingBillingModel(model string, body []byte) string {
	model = strings.TrimSpace(model)
	if IsKling45Model(model) {
		return KlingModel45
	}
	if body != nil && KlingRequestMode(body) == "pro" && klingCapabilityDeclaresPro(model) {
		return model + "-pro"
	}
	return model
}

func klingCapabilityDeclaresPro(model string) bool {
	for _, caps := range VideoStudioCapabilities(model) {
		if slices.Contains(caps.Modes, "pro") {
			return true
		}
	}
	return false
}

// IsKling45Model reports whether model names Kling 4.5 under any alias that
// video2api accepts: kling-v4-5-preview, kling-v4-5, kling-4.5, kling-v4.5 or
// kling-video-v4_5_preview.
func IsKling45Model(model string) bool {
	switch VideoCapabilityModelID(model) {
	case "kling-video-v4-5-preview", "kling-video-v4-5":
		return true
	default:
		return false
	}
}

// KlingDraftBindingTTL outlasts video2api's 14-day draft upgrade window, so an
// upgrade can still find the relay account that made the draft.
const KlingDraftBindingTTL = 15 * 24 * time.Hour

// KlingVideoBindingTTL is the least time a submitted video task stays bound to
// its relay account: KlingDraftBindingTTL for a 480p Kling 4.5 task, whose
// outputs are upgradable drafts, and 0 for the default otherwise.
func KlingVideoBindingTTL(usage KlingRequestUsage) time.Duration {
	if usage.BillingModel == KlingModel45 && usage.VideoResolution == VideoBillingResolution480P {
		return KlingDraftBindingTTL
	}
	return 0
}

// klingDefaultResolution is the tier video2api renders for a video request
// that omits its resolution, so the price check, the reservation and billing
// use the tier that is produced. Motion control and the 4.0 omni and Flash
// routes keep their own defaults in PrepareKlingUsage. "" leaves the tier to
// the billing default.
func klingDefaultResolution(endpoint KlingEndpoint, model string, body []byte) string {
	switch {
	case IsKling45Model(model):
		return VideoBillingResolution480P
	case VideoCapabilityModelID(model) == "kling-video-v3-0-turbo":
		return VideoBillingResolution720P
	}
	switch endpoint {
	case KlingEndpointMotion, KlingEndpointKling4Omni, KlingEndpointFlashText, KlingEndpointFlashImage, KlingEndpointFlashOmni:
		return ""
	}
	// video2api renders pro at 1080p and refuses pro at 720p.
	if KlingRequestMode(body) == "pro" {
		return VideoBillingResolution1080P
	}
	tier, _ := LookupVideoBillingResolution(VideoStudioCapabilities(model)[klingGenerationMode(endpoint)].DefaultResolution)
	return tier
}

func klingGenerationMode(endpoint KlingEndpoint) string {
	if endpoint == KlingEndpointImage2Video || endpoint == KlingEndpointKling4Image {
		return "i2v"
	}
	return "t2v"
}

// KlingForwardBody writes the tier that PrepareKlingUsage chose into a video
// request that omits its resolution, so video2api renders the billed tier:
// resolution on the legacy routes, settings.resolution on the native 4.0
// routes. A request that names a resolution, another route, or a tier that the
// model's catalog does not list for the route is returned unchanged. The same
// body always gives the same result, so a retry sends the same request.
func KlingForwardBody(endpoint KlingEndpoint, model string, body []byte, usage KlingRequestUsage) ([]byte, error) {
	path := "resolution"
	switch endpoint {
	case KlingEndpointText2Video, KlingEndpointImage2Video:
	case KlingEndpointKling4Text, KlingEndpointKling4Image:
		path = "settings.resolution"
	default:
		return body, nil
	}
	if usage.VideoResolution == "" || gjson.GetBytes(body, "resolution").Exists() || gjson.GetBytes(body, "settings.resolution").Exists() {
		return body, nil
	}
	if !slices.Contains(VideoStudioCapabilities(model)[klingGenerationMode(endpoint)].Resolutions, usage.VideoResolution) {
		return body, nil
	}
	return sjson.SetBytes(body, path, usage.VideoResolution)
}

// IsKlingDraftEndpoint reports whether endpoint upgrades a Kling 4.5 draft.
func IsKlingDraftEndpoint(endpoint KlingEndpoint) bool {
	return endpoint == KlingEndpointDraftToVideo || endpoint == KlingEndpointKling45Draft
}

// video2api names every output <task_id>-<index>; a draft_id is one of them.
var klingDraftID = regexp.MustCompile(`^([\x21-\x7e]{1,200})-(\d{1,2})$`)

// KlingDraftSourceTaskID returns draft_id and the task that produced it, which
// is draft_id without its trailing -<index>.
func KlingDraftSourceTaskID(body []byte) (draftID, taskID string, err error) {
	value := gjson.GetBytes(body, "draft_id")
	if value.Type != gjson.String {
		return "", "", errors.New("draft_id is required")
	}
	match := klingDraftID.FindStringSubmatch(value.String())
	if match == nil {
		return "", "", errors.New("draft_id must be an output id from the draft task, such as <task_id>-0")
	}
	return value.String(), match[1], nil
}

// KlingDraftDurationSeconds returns the duration of the output named draftID
// in a video task, from task_result.videos[] or outputs[].
func KlingDraftDurationSeconds(task []byte, draftID string) (int, bool) {
	for _, path := range []string{"task_result.videos", "outputs"} {
		for _, output := range gjson.GetBytes(task, path).Array() {
			if output.Get("id").String() != draftID {
				continue
			}
			duration := output.Get("duration")
			if seconds, ok := positiveKlingDuration(duration); ok {
				return seconds, true
			}
			// Bill a fractional duration as whole seconds, as reference videos are.
			seconds, err := strconv.ParseFloat(strings.TrimSpace(duration.String()), 64)
			if (duration.Type == gjson.String || duration.Type == gjson.Number) && err == nil && seconds > 0 && seconds <= 3600 {
				return int(math.Ceil(seconds)), true
			}
			return 0, false
		}
	}
	return 0, false
}

// KlingRequestJSON validates that a request body is JSON and non-empty.
func KlingRequestJSON(body []byte) bool {
	var v any
	return len(bytes.TrimSpace(body)) > 0 && json.Unmarshal(body, &v) == nil
}
