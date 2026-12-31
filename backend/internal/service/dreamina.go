package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	DreaminaMaxAssetBytes = 32 << 20
	// 1 MiB holds the longest prompt a catalog may allow (DreaminaMaxPromptRunes)
	// even when every character is a 6-byte JSON escape.
	DreaminaMaxRequestBytes = 1 << 20
	// The relay sizes each output by resolution and duration, up to these caps.
	DreaminaMaxVideoBytes    = 1 << 30
	DreaminaMaxImageBytes    = 512 << 20
	dreaminaMaxResponseBytes = 2 << 20
	// ?index=N selects output N of a task, counted from 0.
	DreaminaMaxContentIndex = DreaminaMaxOutputs - 1
)

var (
	dreaminaUUID       = regexp.MustCompile(`^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$`)
	dreaminaRequestKey = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,160}$`)
	dreaminaCallerHash = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// One range only: first-last, first- or -suffix.
	dreaminaByteRange    = regexp.MustCompile(`^bytes=([0-9]{1,18}-[0-9]{0,18}|-[0-9]{1,18})$`)
	dreaminaContentRange = regexp.MustCompile(`^bytes ([0-9]{1,18})-([0-9]{1,18})/([0-9]{1,18})$`)
	dreaminaUnsatisfied  = regexp.MustCompile(`^bytes \*/[0-9]{1,18}$`)
)

// The relay may fetch a large output completely before it sends the first
// byte, for up to 15 minutes; the margin lets its own 504 arrive first. After
// the headers only a stalled read ends a download, never its total duration.
var (
	dreaminaContentHeaderTimeout = 15*time.Minute + 30*time.Second
	dreaminaContentIdleTimeout   = 2 * time.Minute
)

type DreaminaAsset struct {
	ID        string `json:"id"`
	MediaType string `json:"mediaType"`
}

type DreaminaVideoTask struct {
	ID     string             `json:"id"`
	Model  string             `json:"model"`
	Status string             `json:"status"`
	Relay  DreaminaRelayState `json:"relay"`
	Error  *DreaminaTaskError `json:"error,omitempty"`
	Raw    json.RawMessage    `json:"-"`
}

type DreaminaRelayState struct {
	Phase                 string          `json:"phase"`
	MaxCredits            *int            `json:"max_credits,omitempty"`
	ApprovedCreditCeiling *int            `json:"approved_credit_ceiling,omitempty"`
	Outputs               int             `json:"outputs,omitempty"`
	Unit                  string          `json:"unit,omitempty"`
	Billing               json.RawMessage `json:"billing,omitempty"`
	// Delivered outputs in ?index= order, set once the task succeeded.
	ResourceID string   `json:"resource_id,omitempty"`
	Resources  []string `json:"resources,omitempty"`
}

type DreaminaTaskError struct {
	Message     string `json:"message"`
	ServiceCode int    `json:"service_code,omitempty"`
}

type DreaminaUpstreamError struct {
	StatusCode int
	Message    string
	Body       json.RawMessage
	// ContentRange carries "bytes */size" for a 416 content response.
	ContentRange string
}

func (e *DreaminaUpstreamError) Error() string {
	return fmt.Sprintf("Dreamina returned HTTP %d: %s", e.StatusCode, e.Message)
}

func IsDreaminaTaskID(id string) bool {
	return dreaminaUUID.MatchString(id)
}

func (s *OpenAIGatewayService) DreaminaModels(ctx context.Context, account *Account, kind string) ([]DreaminaModel, error) {
	var catalog struct {
		Data []DreaminaModel `json:"data"`
	}
	_, err := s.dreaminaJSON(ctx, account, http.MethodGet, "/models?type="+kind, "", "", nil, 0, &catalog)
	return catalog.Data, err
}

func (s *OpenAIGatewayService) DreaminaQuote(ctx context.Context, account *Account, media string, body []byte, idempotencyKey string) (*DreaminaVideoTask, error) {
	if !dreaminaRequestKey.MatchString(idempotencyKey) {
		return nil, errors.New("invalid Dreamina idempotency key")
	}
	if gjson.GetBytes(body, "quote_id").Exists() || gjson.GetBytes(body, "approved_credit_ceiling").Exists() {
		return nil, errors.New("credit approval is forbidden on a Dreamina quote")
	}
	return s.dreaminaSubmit(ctx, account, media, body, idempotencyKey)
}

func (s *OpenAIGatewayService) DreaminaApprove(ctx context.Context, account *Account, media string, body []byte, idempotencyKey, quoteID string, approvedCreditCeiling int) (*DreaminaVideoTask, error) {
	if !IsDreaminaTaskID(quoteID) || !dreaminaRequestKey.MatchString(idempotencyKey) || approvedCreditCeiling < 0 || approvedCreditCeiling > math.MaxInt32 {
		return nil, errors.New("invalid Dreamina quote confirmation")
	}
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return nil, errors.New("invalid Dreamina quote body")
	}
	confirmed, err := sjson.SetBytes(body, "quote_id", quoteID)
	if err != nil {
		return nil, err
	}
	confirmed, err = sjson.SetBytes(confirmed, "approved_credit_ceiling", approvedCreditCeiling)
	if err != nil {
		return nil, err
	}
	task, err := s.dreaminaSubmit(ctx, account, media, confirmed, idempotencyKey)
	if err == nil && task.ID != quoteID {
		return nil, errors.New("unexpected task ID in Dreamina confirmation")
	}
	return task, err
}

func (s *OpenAIGatewayService) DreaminaStatus(ctx context.Context, account *Account, media string, taskID string) (*DreaminaVideoTask, error) {
	if !IsDreaminaTaskID(taskID) {
		return nil, errors.New("invalid Dreamina task ID")
	}
	var task DreaminaVideoTask
	raw, err := s.dreaminaJSON(ctx, account, http.MethodGet, "/"+media+"/"+taskID, "", "", nil, 0, &task)
	if err != nil {
		return nil, err
	}
	if task.ID != taskID || task.Status == "" {
		return nil, errors.New("invalid task status from Dreamina")
	}
	task.Raw = raw
	return &task, nil
}

func DreaminaAssetMediaType(contentType string) string {
	switch contentType {
	case "image/png", "image/jpeg", "image/webp":
		return "image"
	case "video/mp4", "video/quicktime":
		return "video"
	case "audio/mpeg", "audio/wav", "audio/x-wav":
		return "audio"
	default:
		return ""
	}
}

func (s *OpenAIGatewayService) DreaminaUploadAsset(ctx context.Context, account *Account, body io.Reader, size int64, contentType string) (*DreaminaAsset, error) {
	contentType, _, err := mime.ParseMediaType(contentType)
	kind := DreaminaAssetMediaType(contentType)
	if err != nil || kind == "" || body == nil || size < 1 || size > DreaminaMaxAssetBytes {
		return nil, errors.New("invalid Dreamina reference upload")
	}
	var asset DreaminaAsset
	_, err = s.dreaminaJSON(ctx, account, http.MethodPost, "/assets", "", contentType, body, size, &asset)
	if err != nil {
		return nil, err
	}
	if !IsDreaminaTaskID(asset.ID) || asset.MediaType != kind {
		return nil, errors.New("invalid reference asset from Dreamina")
	}
	return &asset, nil
}

// DreaminaContent opens output index of a succeeded task. The caller owns
// resp.Body and streams it after authorizing access to taskID. byteRange is
// forwarded only when it names a single range; the response is then 200 or 206.
func (s *OpenAIGatewayService) DreaminaContent(ctx context.Context, account *Account, media string, taskID string, index int, byteRange string) (*http.Response, error) {
	if !IsDreaminaTaskID(taskID) {
		return nil, errors.New("invalid Dreamina task ID")
	}
	if index < 0 || index > DreaminaMaxContentIndex {
		return nil, &DreaminaUpstreamError{StatusCode: http.StatusBadRequest, Message: "Invalid Dreamina output index"}
	}
	endpoint := "/" + media + "/" + taskID + "/content"
	if index > 0 {
		endpoint += "?index=" + strconv.Itoa(index)
	}
	if !dreaminaByteRange.MatchString(byteRange) {
		byteRange = ""
	}
	accept, maxBytes := "video/mp4", int64(DreaminaMaxVideoBytes)
	if media == "images" {
		accept, maxBytes = "image/png, image/jpeg, image/webp", DreaminaMaxImageBytes
	}
	ctx, cancel := context.WithCancel(ctx)
	headers := time.AfterFunc(dreaminaContentHeaderTimeout, cancel)
	resp, err := s.dreaminaRequest(WithHTTPUpstreamProfile(ctx, HTTPUpstreamProfileMediaDownload), account, http.MethodGet, endpoint, "", "", nil, 0, accept, byteRange)
	if !headers.Stop() {
		if err == nil {
			_ = resp.Body.Close()
		}
		cancel()
		return nil, &DreaminaUpstreamError{StatusCode: http.StatusGatewayTimeout, Message: "Dreamina content did not start in time"}
	}
	if err != nil {
		cancel()
		return nil, err
	}
	// From here on only a read that makes no progress ends the transfer.
	resp.Body = newDreaminaIdleBody(resp.Body, dreaminaContentIdleTimeout, cancel)
	if err = checkDreaminaContent(resp, media, byteRange != "", maxBytes); err != nil {
		_ = resp.Body.Close()
		return nil, err
	}
	return resp, nil
}

func checkDreaminaContent(resp *http.Response, media string, ranged bool, maxBytes int64) error {
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && ranged {
		out := readDreaminaError(resp)
		if value := resp.Header.Get("Content-Range"); dreaminaUnsatisfied.MatchString(value) {
			out.ContentRange = value
		}
		return out
	}
	partial := resp.StatusCode == http.StatusPartialContent && ranged
	if resp.StatusCode != http.StatusOK && !partial {
		return readDreaminaError(resp)
	}
	contentType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	validType := contentType == "video/mp4"
	if media == "images" {
		validType = DreaminaAssetMediaType(contentType) == "image"
	}
	invalid := errors.New("invalid media content from Dreamina")
	if err != nil || !validType || resp.ContentLength < 1 || resp.ContentLength > maxBytes {
		return invalid
	}
	start, end := int64(0), resp.ContentLength-1
	contentRange := resp.Header.Get("Content-Range")
	resp.Header.Del("Content-Range")
	if partial {
		bounds := dreaminaContentRange.FindStringSubmatch(contentRange)
		if bounds == nil {
			return invalid
		}
		start, _ = strconv.ParseInt(bounds[1], 10, 64)
		end, _ = strconv.ParseInt(bounds[2], 10, 64)
		total, _ := strconv.ParseInt(bounds[3], 10, 64)
		if end < start || end-start+1 != resp.ContentLength || end >= total || total > maxBytes {
			return invalid
		}
		resp.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
	}
	resp.Header.Set("Content-Type", contentType)
	if resp.Header.Get("Accept-Ranges") != "bytes" {
		resp.Header.Del("Accept-Ranges")
	}
	if media == "images" || partial && (start > 0 || end < 11) {
		// Later byte ranges carry no container header.
		return nil
	}
	count := 16
	if partial {
		count = 12
	}
	body := bufio.NewReader(resp.Body)
	head, err := body.Peek(count)
	if err != nil || videoHeaderType(contentType, head) != "video/mp4" ||
		!partial && int64(binary.BigEndian.Uint32(head)) > resp.ContentLength {
		return invalid
	}
	resp.Body = &videoBody{Reader: body, Closer: resp.Body}
	return nil
}

// dreaminaIdleBody cancels a download when one read waits longer than idle.
// Time spent outside Read, such as writing to a paused client, never counts.
type dreaminaIdleBody struct {
	io.ReadCloser
	idle   time.Duration
	timer  *time.Timer
	cancel context.CancelFunc
}

func newDreaminaIdleBody(body io.ReadCloser, idle time.Duration, cancel context.CancelFunc) *dreaminaIdleBody {
	timer := time.AfterFunc(idle, cancel)
	timer.Stop()
	return &dreaminaIdleBody{ReadCloser: body, idle: idle, timer: timer, cancel: cancel}
}

func (b *dreaminaIdleBody) Read(p []byte) (int, error) {
	b.timer.Reset(b.idle)
	n, err := b.ReadCloser.Read(p)
	b.timer.Stop()
	return n, err
}

func (b *dreaminaIdleBody) Close() error {
	b.timer.Stop()
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

func (s *OpenAIGatewayService) dreaminaSubmit(ctx context.Context, account *Account, media string, body []byte, idempotencyKey string) (*DreaminaVideoTask, error) {
	if len(body) == 0 || len(body) > DreaminaMaxRequestBytes || !json.Valid(body) || !gjson.ParseBytes(body).IsObject() {
		return nil, errors.New("invalid Dreamina generation request")
	}
	var task DreaminaVideoTask
	raw, err := s.dreaminaJSON(ctx, account, http.MethodPost, "/"+media, idempotencyKey, "application/json", bytes.NewReader(body), int64(len(body)), &task)
	if err != nil {
		return nil, err
	}
	if !IsDreaminaTaskID(task.ID) || task.Status == "" {
		return nil, errors.New("invalid task from Dreamina")
	}
	task.Raw = raw
	return &task, nil
}

func (s *OpenAIGatewayService) dreaminaJSON(ctx context.Context, account *Account, method, endpoint, key, contentType string, body io.Reader, size int64, out any) (json.RawMessage, error) {
	resp, err := s.dreaminaRequest(ctx, account, method, endpoint, key, contentType, body, size, "application/json", "")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, readDreaminaError(resp)
	}
	raw, err := readUpstreamResponseBodyLimited(resp.Body, min(dreaminaMaxResponseBytes, resolveUpstreamResponseReadLimit(s.cfg)))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return nil, errors.New("invalid JSON response from Dreamina")
	}
	return raw, nil
}

func readDreaminaError(resp *http.Response) *DreaminaUpstreamError {
	out := &DreaminaUpstreamError{StatusCode: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	if resp.StatusCode < http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		// These statuses describe the server credential or transport, not the caller.
		out.StatusCode = http.StatusBadGateway
		out.Message = "Dreamina upstream authorization or transport failed"
		return out
	}
	raw, err := readUpstreamResponseBodyLimited(resp.Body, 64<<10)
	if err != nil {
		return out
	}
	var payload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &payload) == nil {
		if message := strings.TrimSpace(payload.Error.Message); message != "" {
			out.Message = message
		}
		out.Body = raw
	}
	return out
}

func dreaminaRelayURL(base, endpoint string) (*url.URL, error) {
	destination, err := url.Parse(base)
	if err != nil || destination.User != nil || destination.RawQuery != "" || destination.Fragment != "" {
		return nil, errors.New("invalid Dreamina base URL")
	}
	suffix, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	// Kling account model URLs may end in /v1 or /v1/models. Preserve a relay
	// prefix used by operator deployments while selecting Dreamina's own path.
	prefix := strings.TrimRight(destination.Path, "/")
	for _, ending := range []string{"/dreamina/v1", "/kling/v1/models", "/kling/v1", "/v1/models", "/v1"} {
		if trimmed, ok := strings.CutSuffix(prefix, ending); ok {
			prefix = trimmed
			break
		}
	}
	destination.Path = prefix + "/dreamina/v1" + suffix.Path
	destination.RawPath = ""
	destination.RawQuery = suffix.RawQuery
	return destination, nil
}

// dreaminaCaller is the end user's hash that the handler set with WithKlingCaller.
func dreaminaCaller(ctx context.Context) string {
	caller, _ := ctx.Value(klingCallerContext{}).(string)
	if !dreaminaCallerHash.MatchString(caller) {
		return ""
	}
	return caller
}

func (s *OpenAIGatewayService) dreaminaRequest(ctx context.Context, account *Account, method, endpoint, key, contentType string, body io.Reader, size int64, accept, byteRange string) (*http.Response, error) {
	if account == nil || !account.IsKling() || s.httpUpstream == nil {
		return nil, errors.New("a Kling account with an upstream transport is required for Dreamina")
	}
	// The relay scopes uploads, tasks and the reference quota by this hash.
	// Without it every user would share one anonymous pool; only the catalog
	// is the same for everyone.
	caller := dreaminaCaller(ctx)
	if caller == "" && !strings.HasPrefix(endpoint, "/models") {
		return nil, errors.New("missing Dreamina caller")
	}
	base, err := s.validateUpstreamBaseURL(account.GetKlingBaseURL())
	if err != nil {
		return nil, err
	}
	destination, err := dreaminaRelayURL(base, endpoint)
	if err != nil {
		return nil, err
	}

	accessKey, secretKey := account.GetKlingAccessSecret()
	token, err := BuildKlingJWT(accessKey, secretKey, time.Now())
	if err != nil {
		return nil, err
	}
	ctx = WithHTTPUpstreamRedirectsDisabled(ctx)
	req, err := http.NewRequestWithContext(ctx, method, destination.String(), body)
	if err != nil {
		return nil, err
	}
	req.ContentLength = size
	if method == http.MethodPost {
		// A transport retry may replay a credit-bearing confirmation. The
		// caller recovers by checking the original task first.
		req.GetBody = nil
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", accept)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if caller != "" {
		req.Header.Set("X-Video2api-Caller", caller)
	}
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		return nil, fmt.Errorf("transport to Dreamina failed: %s", sanitizeStreamError(err))
	}
	return resp, nil
}
