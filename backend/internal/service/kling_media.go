package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/tidwall/gjson"
)

const KlingMaxMediaBytes = 30 << 20

type klingMotionMS struct{}
type klingElementSources struct{}

func (s *OpenAIGatewayService) KlingUpload(ctx context.Context, a *Account, source io.Reader, size int64, contentType string) (*http.Response, error) {
	return s.doKling(ctx, a, http.MethodPost, "/v1/reference-media", contentType, source, size)
}

// Only read the authenticated relay's metadata; never accept caller estimates for billing.
func (s *OpenAIGatewayService) klingMetadata(ctx context.Context, a *Account, path string) (gjson.Result, error) {
	resp, err := s.doKling(ctx, a, http.MethodGet, path, "", nil, 0)
	if err != nil {
		return gjson.Result{}, errors.New("Kling metadata unavailable")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == 404 {
		return gjson.Result{}, errors.New("Kling resource not found")
	}
	if err != nil || resp.StatusCode != 200 || !gjson.ValidBytes(raw) || gjson.GetBytes(raw, "code").Raw != "0" {
		return gjson.Result{}, errors.New("unable to verify Kling metadata")
	}
	return gjson.GetBytes(raw, "data"), nil
}

var motionIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

func (s *OpenAIGatewayService) KlingMediaContext(ctx context.Context, a *Account, body []byte, motion bool) (context.Context, error) {
	if motion {
		id := gjson.GetBytes(body, "motion_id")
		if id.Type != gjson.String || !motionIDPattern.MatchString(id.String()) || id.String() == "." || id.String() == ".." || gjson.GetBytes(body, "video_url").Exists() {
			return ctx, errors.New("provide one valid motion_id or video_url")
		}
		data, err := s.klingMetadata(ctx, a, "/v1/motions/"+url.PathEscape(id.String()))
		if err != nil {
			return ctx, err
		}
		ms := data.Get("duration_ms")
		if ms.Type != gjson.Number || ms.Int() < 3000 || ms.Int() > 30500 || ms.Float() != float64(ms.Int()) {
			return ctx, errors.New("motion duration unavailable or outside limits")
		}
		return context.WithValue(ctx, klingMotionMS{}, ms.Int()), nil
	}
	ids := map[string]bool{}
	for _, v := range gjson.GetBytes(body, "elements").Array() {
		ids[v.Get("id").String()] = true
	}
	for _, v := range gjson.GetBytes(body, "contents").Array() {
		if v.Get("type").String() == "element" {
			ids[v.Get("element_id").String()] = true
		}
	}
	if len(ids) == 0 {
		return ctx, nil
	}
	if len(ids) > 10 {
		return ctx, errors.New("too many element references")
	}
	data, err := s.klingMetadata(ctx, a, "/v1/elements")
	if err != nil {
		return ctx, err
	}
	var sources []string
	for _, v := range data.Array() {
		id := v.Get("id").String()
		if !ids[id] || v.Get("status").String() != "ready" {
			continue
		}
		switch v.Get("type").String() {
		case "video":
			sources = append(sources, v.Get("video").String())
		case "image":
		default:
			return ctx, errors.New("unknown element type")
		}
		delete(ids, id)
	}
	if len(ids) != 0 {
		return ctx, errors.New("element not found or not ready for this API key")
	}
	return context.WithValue(ctx, klingElementSources{}, sources), nil
}

func ValidateKlingElementVideo(ctx context.Context, raw string) error {
	_, err := klingReferenceProbe(ctx, raw)
	return err
}

func buildKlingMotionRequest(body []byte) (KlingEndpoint, []byte, string, error) {
	model := KlingRequestModel(body)
	if model != "kling-v3" && model != "kling-v2-6" {
		return "", nil, "", errors.New("motion requires kling-v3 or kling-v2-6")
	}
	out := map[string]any{"model_name": model}
	valid := true
	gjson.ParseBytes(body).ForEach(func(k, v gjson.Result) bool {
		switch k.String() {
		case "model", "model_name", "video_mode":
		case "prompt", "image_url", "video_url", "motion_id", "character_orientation", "keep_original_sound", "resolution":
			out[k.String()] = v.Value()
		default:
			valid = false
		}
		return valid
	})
	if !valid {
		return "", nil, "", errors.New("unsupported motion field; duration comes from the source")
	}
	raw, err := json.Marshal(out)
	return KlingEndpointMotion, raw, model, err
}

// Cache per upstream account, never per user. Apply group restrictions after lookup.
type KlingModel struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Capabilities struct {
		Tools  []string                       `json:"tools"`
		ByTool map[string]map[string][]string `json:"by_tool"`
	} `json:"capabilities"`
}
type klingModelCache struct {
	sync.Mutex
	until  time.Time
	origin string
	models []KlingModel
}

func (s *OpenAIGatewayService) liveKlingModels(ctx context.Context, a *Account) ([]KlingModel, error) {
	value, _ := s.klingCatalogs.LoadOrStore(a.ID, &klingModelCache{})
	cache := value.(*klingModelCache)
	cache.Lock()
	defer cache.Unlock()
	origin := fmt.Sprintf("%s/%d", a.GetKlingBaseURL(), a.UpdatedAt.UnixNano())
	if time.Now().Before(cache.until) && cache.origin == origin {
		return cache.models, nil
	}
	data, err := s.klingMetadata(ctx, a, "/v1/models")
	if err != nil {
		return nil, err
	}
	var models []KlingModel
	if json.Unmarshal([]byte(data.Get("models").Raw), &models) != nil || models == nil {
		return nil, errors.New("invalid Kling catalog")
	}
	cache.origin, cache.models, cache.until = origin, models, time.Now().Add(time.Minute)
	return models, nil
}

func (s *OpenAIGatewayService) KlingGroupModels(ctx context.Context, gid int64) ([]KlingModel, error) {
	if s == nil || s.accountRepo == nil {
		return nil, ErrNoAvailableAccounts
	}
	accounts, err := s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, gid, PlatformKling)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var out []KlingModel
	seen := map[string]bool{}
	ok := false
	for i := range accounts {
		a := &accounts[i]
		if !a.IsKling() {
			continue
		}
		models, err := s.liveKlingModels(ctx, a)
		if err != nil {
			continue
		}
		ok = true
		for _, m := range models {
			if m.ID == "" || seen[m.ID] || !a.IsModelSupported(m.ID) {
				continue
			}
			seen[m.ID] = true
			out = append(out, m)
		}
	}
	if !ok {
		return nil, ErrNoAvailableAccounts
	}
	return out, nil
}

// Capabilities are an upper bound. Never expand the local contract or grant unpriced tiers.
func (m KlingModel) VideoModes(base map[string]VideoCapabilities) map[string]VideoCapabilities {
	if len(m.Capabilities.Tools) == 0 {
		return base
	}
	modes := make(map[string]VideoCapabilities)
	for name, cap := range base {
		tool := map[string]string{"t2v": "text_to_video", "i2v": "image_to_video", "reference": "omni_ref_video", "motion": "motion_control"}[name]
		if name == "reference" && IsKling45Model(m.ID) {
			tool = "image_to_video"
		}
		if !slices.Contains(m.Capabilities.Tools, tool) {
			continue
		}
		fields := m.Capabilities.ByTool[tool]
		if len(fields["resolution"]) > 0 {
			cap.Resolutions = slices.DeleteFunc(slices.Clone(cap.Resolutions), func(r string) bool { return r != "" && !slices.Contains(fields["resolution"], r) })
		}
		if fields != nil {
			cap.MaxOutputs = 1
			for _, v := range fields["imageCount"] {
				if n, e := strconv.Atoi(v); e == nil && n > cap.MaxOutputs && n <= 4 && name != "motion" {
					cap.MaxOutputs = n
				}
			}
			_, cap.HDR = fields["hdr"]
			if _, ok := fields["dynamic_range"]; ok {
				cap.HDR = true
			}
			cap.HDR = cap.HDR && VideoCapabilityModelID(m.ID) == "kling-video-v4-0"
			_, camel := fields["motionId"]
			_, snake := fields["motion_id"]
			cap.MotionLibrary = name == "motion" && (camel || snake)
		}
		modes[name] = cap
	}
	return modes
}
