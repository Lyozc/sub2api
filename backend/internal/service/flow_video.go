package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/videocaps"
	"github.com/tidwall/gjson"
	"golang.org/x/net/html"
)

func IsFlowModel(model string) bool { return videocaps.IsFlowModel(model) }
func FlowModels() []string          { return videocaps.FlowModels() }

func FilterFlowModels(ids []string) []string {
	var result []string
	for _, id := range ids {
		if IsFlowModel(strings.TrimSuffix(id, "-extend")) {
			result = append(result, id)
		}
	}
	return result
}

func FlowCapabilities(model string) map[string]VideoCapabilities {
	return videocaps.FlowCapabilities(model)
}

func FlowPrices(model string, g *Group) map[string]float64 {
	prices := map[string]float64{}
	for _, res := range FlowCapabilities(model)["t2v"].Resolutions {
		if unit := LookupVideoModelPrice(g.VideoModelPrices, model, res); MediaPriceConfigured(unit) {
			prices[res] = *unit * resolveVideoRateMultiplier(&APIKey{Group: g}, g.RateMultiplier)
		}
	}
	return prices
}

type FlowTask struct {
	ID, Model, Resolution, Ratio, Status, Hash string
	AccountID                                  int64
	Duration                                   int
	CreatedAt                                  time.Time
	// Only the gateway sees relay URLs and media IDs.
	URL, MediaID                              string
	GroupID, UserID, APIKeyID, SubscriptionID int64
	UpstreamModel, InboundEndpoint            string
	TotalCost, ActualCost                     float64
	GeneratedAt                               time.Time
}

type FlowPlan struct {
	Task                            FlowTask
	SourceID, Prompt, UpstreamModel string
	Images                          []string
}

var flowID = regexp.MustCompile("^flow_[0-9a-f]{32}$")

func IsFlowTaskID(id string) bool { return flowID.MatchString(id) }

var flowMediaID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,160}$")

func ParseFlowPlan(raw []byte) (FlowPlan, error) {
	var p FlowPlan
	if !gjson.ValidBytes(raw) || !gjson.ParseBytes(raw).IsObject() {
		return p, errors.New("expected JSON object")
	}
	b := gjson.ParseBytes(raw)
	seen := map[string]bool{}
	invalid := false
	b.ForEach(func(k, v gjson.Result) bool {
		if seen[k.Str] {
			invalid = true
			return false
		}
		seen[k.Str] = true
		switch k.Str {
		case "prompt", "model", "resolution", "aspect_ratio", "source_task_id", "video_mode":
			invalid = v.Type != gjson.String
		case "image", "duration", "reference_images", "reference_media":
		default:
			invalid = true
		}
		return !invalid
	})
	if invalid {
		return p, errors.New("unsupported or duplicate Flow field")
	}
	t := &p.Task
	t.Model = b.Get("model").Str
	if !IsFlowModel(t.Model) {
		return p, errors.New("use a Flow base model; supply source_task_id for extensions")
	}
	p.Prompt = strings.TrimSpace(b.Get("prompt").Str)
	if p.Prompt == "" || len([]rune(p.Prompt)) > 4000 {
		return p, errors.New("prompt must contain 1-4000 characters")
	}
	t.Ratio = firstNonEmpty(b.Get("aspect_ratio").Str, "16:9")
	t.Resolution = firstNonEmpty(b.Get("resolution").Str, "720p")
	d := b.Get("duration")
	t.Duration = int(d.Int())
	mode := VideoStudioRequestMode(raw)
	p.SourceID = b.Get("source_task_id").Str
	if seen["source_task_id"] {
		if !flowID.MatchString(p.SourceID) || seen["image"] || seen["reference_images"] || seen["reference_media"] || seen["video_mode"] {
			return p, errors.New("invalid extension source or mixed references")
		}
		mode = "extend"
	}
	caps, ok := FlowCapabilities(t.Model)[mode]
	if !ok || d.Type != gjson.Number || d.Float() != float64(t.Duration) || !slices.Contains(caps.Durations, t.Duration) || !slices.Contains(caps.Resolutions, t.Resolution) || !slices.Contains(caps.Ratios, t.Ratio) {
		return p, errors.New("unsupported Flow mode, duration, resolution or aspect ratio")
	}
	if err := ValidateVideoReferences(raw); err != nil {
		return p, err
	}
	if seen["image"] {
		src := b.Get("image.url").Str
		if err := validateVideoFirstFrame(src, caps); err != nil {
			return p, err
		}
		p.Images = []string{src}
	} else if seen["reference_images"] || seen["reference_media"] || seen["video_mode"] {
		if caps.References == nil {
			return p, errors.New("missing image references")
		}
		for _, slot := range caps.References.ImageSlots {
			for _, item := range b.Get("reference_images").Array() {
				if item.Get("name").Str != slot {
					continue
				}
				src := item.Get("url").Str
				if !strings.HasPrefix(src, "data:image/") {
					return p, errors.New("inline image data required for Flow")
				}
				p.Images = append(p.Images, src)
			}
		}
		if len(p.Images) == 0 {
			return p, errors.New("missing image references")
		}
	}
	name := t.Model
	if mode == "extend" {
		name += "-extend"
	} else if strings.HasPrefix(name, "veo-") {
		switch mode {
		case "i2v":
			name += "-i2v"
		case "reference":
			name += "-r2v"
		}
	}
	orientation := "landscape"
	if t.Ratio == "9:16" {
		orientation = "portrait"
	}
	p.UpstreamModel = fmt.Sprintf("%s-%ds-%s", name, t.Duration, orientation)
	if t.Resolution == "360p" {
		p.UpstreamModel += "-360p"
	}
	return p, nil
}

func (p FlowPlan) Payload(media string) ([]byte, error) {
	content := []any{map[string]string{"type": "text", "text": p.Prompt}}
	images := p.Images
	if p.SourceID != "" {
		if !flowMediaID.MatchString(media) {
			return nil, errors.New("missing extension source")
		}
		images = []string{"extend://" + media}
	}
	for _, src := range images {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]string{"url": src}})
	}
	return json.Marshal(map[string]any{"model": p.UpstreamModel, "stream": true, "messages": []any{map[string]any{"role": "user", "content": content}}})
}

func (s *OpenAIGatewayService) FlowAccounts(ctx context.Context, gid int64, model string, extend bool, source int64) ([]Account, error) {
	accounts, err := s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, gid, PlatformFlow)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(accounts, func(a Account) bool {
		if a.Platform != PlatformFlow || !a.IsSchedulable() || (source != 0 && source != a.ID) || validateMediaRelayAccount(&a) != nil {
			return true
		}
		return !flowModelEnabled(&a, model, extend)
	}), nil
}

// Flow returns the final video in OpenAI SSE content. Progress and reasoning
// are never exposed as an output, even if they contain markup.
func readFlowStream(r io.Reader) (string, string, error) {
	scanner := bufio.NewScanner(io.LimitReader(r, 8<<20))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var content strings.Builder
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		if !gjson.Valid(data) || gjson.Get(data, "error").Exists() {
			return "", "", errors.New("invalid or rejected Flow stream")
		}
		_, _ = content.WriteString(gjson.Get(data, "choices.0.delta.content").Str)
		if content.Len() > 128<<10 {
			return "", "", errors.New("oversize Flow response")
		}
	}
	if err := scanner.Err(); err != nil {
		return "", "", err
	}
	z := html.NewTokenizer(strings.NewReader(content.String()))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return "", "", errors.New("missing Flow video")
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tok := z.Token()
		if tok.Data != "video" {
			continue
		}
		var src, id string
		for _, attr := range tok.Attr {
			switch attr.Key {
			case "src":
				src = attr.Val
			case "data-media-id":
				if attr.Val != "None" && attr.Val != "null" && flowMediaID.MatchString(attr.Val) {
					id = attr.Val
				}
			}
		}
		if src != "" {
			return src, id, nil
		}
	}
}

var flowCachePath = regexp.MustCompile("^/tmp/[A-Za-z0-9_-]+[.]mp4$")
var flowGoogleVideoPath = regexp.MustCompile("^/video/[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")

func flowOutputURL(base, src string) (string, error) {
	u, err := url.Parse(src)
	if err != nil || u.User != nil || u.Fragment != "" {
		return "", errors.New("invalid Flow video URL")
	}
	if flowCachePath.MatchString(u.Path) && u.RawQuery == "" {
		// Relay cache URLs may use the server's loopback address. Only ever
		// access its fixed cache path on the configured origin, without a key.
		b, err := url.Parse(base)
		if err != nil {
			return "", err
		}
		return b.Scheme + "://" + b.Host + u.Path, nil
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "https" && host == "flow-content.google" && u.Port() == "" && u.RawPath == "" && flowGoogleVideoPath.MatchString(u.Path) {
		// Keep the signed query intact, server-side only. Do not follow redirects.
		return u.String(), nil
	}
	allowedHost := host == "storage.googleapis.com" || strings.HasSuffix(host, ".googleusercontent.com") ||
		strings.HasSuffix(host, ".googlevideo.com") || strings.HasSuffix(host, ".storage.googleapis.com")
	if u.Scheme != "https" || u.Port() != "" || !allowedHost {
		return "", errors.New("unsupported Flow video host")
	}
	return u.String(), nil
}

func (s *OpenAIGatewayService) GenerateFlow(ctx context.Context, a *Account, p FlowPlan, media string) (string, string, error) {
	base, err := s.validateUpstreamBaseURL(a.GetOpenAIBaseURL())
	if err != nil {
		return "", "", err
	}
	raw, err := p.Payload(media)
	if err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(WithHTTPUpstreamRedirectsDisabled(ctx), http.MethodPost, buildOpenAIEndpointURL(base, "/v1/chat/completions"), bytes.NewReader(raw))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+a.GetOpenAIProtocolAPIKey())
	resp, err := s.httpUpstream.Do(req, upstreamModelsProxyURL(a), a.ID, a.Concurrency)
	if err != nil {
		return "", "", errors.New("failed to connect to Flow")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return "", "", fmt.Errorf("unexpected Flow HTTP status %d", resp.StatusCode)
	}
	src, id, err := readFlowStream(resp.Body)
	if err != nil {
		return "", "", err
	}
	output, err := flowOutputURL(base, src)
	if err != nil {
		return "", "", err
	}
	// Retry delivery probes only. The upstream POST has already succeeded.
	for attempt := 0; attempt < 3; attempt++ {
		probe, probeErr := FlowDownload(ctx, output, "bytes=0-31")
		if probeErr == nil {
			var header [12]byte
			_, probeErr = io.ReadFull(probe.Body, header[:])
			_ = probe.Body.Close()
			if probeErr == nil && videoHeaderType(probe.Header.Get("Content-Type"), header[:]) == "video/mp4" {
				return output, id, nil
			}
		}
		if attempt < 2 {
			select {
			case <-ctx.Done():
				return "", "", ctx.Err()
			case <-time.After(time.Duration(attempt+1) * time.Second):
			}
		}
	}
	return "", "", errors.New("invalid or unavailable Flow MP4 output")
}

func FlowDownload(ctx context.Context, src, byteRange string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return nil, errors.New("invalid download URL")
	}
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	resp, err := grokMediaPublicVideoClient.Do(req)
	if err != nil {
		return nil, errors.New("failed to download Flow video")
	}
	if err = validateGrokMediaPublicVideoResponse(resp); err != nil || resp.ContentLength == 0 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("invalid Flow media response (%d)", resp.StatusCode)
	}
	if err = prepareVideoContent(resp, byteRange); err != nil {
		_ = resp.Body.Close()
		return nil, err
	}
	resp.Body = http.MaxBytesReader(nil, resp.Body, grokMediaPublicVideoMaxBytes)
	return resp, nil
}

// Extension support must be explicitly declared by the same account that
// serves the base model. A missing mapping is not evidence of support.
func flowModelEnabled(a *Account, model string, extend bool) bool {
	mapping := a.GetModelMapping()
	if extend {
		return mapping[model] == model && mapping[model+"-extend"] == model+"-extend"
	}
	return len(mapping) == 0 || mapping[model] == model
}

func (s *GatewayService) FlowCatalog(ctx context.Context, g *Group) []string {
	accounts, err := s.listModelCatalogAccounts(ctx, &g.ID)
	if err != nil {
		return nil
	}
	var ids []string
	for _, model := range FlowModels() {
		base, extend := strings.CutSuffix(model, "-extend")
		if !g.ModelAllowlist.Allows(base) || !g.ModelAllowlist.Allows(model) {
			continue
		}
		for i := range accounts {
			a := &accounts[i]
			if a.Platform == PlatformFlow && a.IsSchedulable() && validateMediaRelayAccount(a) == nil && flowModelEnabled(a, base, extend) {
				ids = append(ids, model)
				break
			}
		}
	}
	return ids
}
