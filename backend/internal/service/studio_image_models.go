package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"net/http"
	"slices"
	"strings"
)

// These are the text-to-image parameters understood by the relay adapter.
// The upstream account mapping, admission rules and rates further narrow them.
type StudioImageCapabilities struct {
	Resolutions       []string `json:"resolutions"`
	Ratios            []string `json:"ratios"`
	DefaultResolution string   `json:"default_resolution"`
	PromptMax         int      `json:"prompt_max"`
	Approval          bool     `json:"approval"`
}

func KlingImageCapabilities(model string) *StudioImageCapabilities {
	caps := &StudioImageCapabilities{Ratios: []string{"1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9"}, DefaultResolution: "1k", PromptMax: 2500}
	switch model {
	case "kling-image-v4_0", "kling-image-v4", "kolors-v4":
		caps.Resolutions = []string{"2k", "4k", "8k"}
		caps.DefaultResolution = "2k"
		caps.Ratios = append(caps.Ratios, "auto")
	case "kling-image-v3_0", "gemini-3.1-flash-image", "gemini-3-pro-image", "gpt-image-2", "gpt-image-2.5":
		caps.Resolutions = []string{"1k", "2k", "4k"}
		caps.Ratios = append(caps.Ratios, "4:5", "5:4", "auto")
	case "kolors", "kolors-v3", "kolors-v3.0", "kolors-3.0", "kolors-v3-0", "kolors-3.0-omni", "kling-image-o1":
		caps.Resolutions = []string{"1k", "2k"}
	default:
		return nil
	}
	return caps
}

func (m DreaminaModel) ImageStudioCapabilities() *StudioImageCapabilities {
	for _, mode := range m.Modes {
		if mode.Name != "t2i" {
			continue
		}
		caps := &StudioImageCapabilities{Approval: true, PromptMax: mode.flag("--prompt").MaxLength, Ratios: slices.Clone(mode.flag("--ratio").Values)}
		if caps.PromptMax <= 0 || caps.PromptMax > 12000 {
			caps.PromptMax = 12000
		}
		for _, r := range mode.flag("--resolution").Values {
			if DreaminaImageBillingTier(r) != "" {
				caps.Resolutions = append(caps.Resolutions, strings.ToLower(r))
			}
		}
		if len(caps.Ratios) > 0 && len(caps.Resolutions) > 0 {
			caps.DefaultResolution = caps.Resolutions[0]
			return caps
		}
	}
	return nil
}

func (s *GatewayService) KlingCatalog(ctx context.Context, gid int64, kind string) []string {
	accounts, err := s.listModelCatalogAccounts(ctx, &gid)
	if err != nil {
		return nil
	}
	var ids []string
	for i := range accounts {
		a := &accounts[i]
		access, secret := a.GetKlingAccessSecret()
		if !a.IsSchedulable() || access == "" || secret == "" {
			continue
		}
		// An empty mapping cannot certify image access on a video-only relay.
		for model, target := range a.GetModelMapping() {
			supported := kind == MediaImage && KlingImageCapabilities(model) != nil || kind == MediaVideo && IsKlingVideoModel(model)
			if model == target && supported && !slices.Contains(ids, model) {
				ids = append(ids, model)
			}
		}
	}
	slices.Sort(ids)
	return ids
}

// Fetch only the signed URL supplied in a bound, completed task. The guarded
// CDN transport disallows private addresses, redirects and account headers.
func KlingImageContent(ctx context.Context, raw string) ([]byte, string, error) {
	status, _ := json.Marshal(map[string]string{"status": "completed", "video_url": raw})
	target, err := grokMediaPublicVideoContentURL(status, "")
	if err != nil || target == "" {
		return nil, "", errors.New("invalid image URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", errors.New("invalid image request")
	}
	resp, err := klingMediaContentClient.Do(req)
	if err != nil {
		return nil, "", errors.New("image download unavailable")
	}
	defer func() { _ = resp.Body.Close() }()
	const limit = 32 << 20
	if resp.StatusCode != 200 || resp.ContentLength > limit {
		return nil, "", errors.New("invalid image response")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) == 0 || len(data) > limit || resp.ContentLength > 0 && resp.ContentLength != int64(len(data)) {
		return nil, "", errors.New("incomplete image")
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || !slices.Contains([]string{"png", "jpeg", "webp"}, kind) {
		return nil, "", errors.New("invalid image")
	}
	return data, "image/" + kind, nil
}
