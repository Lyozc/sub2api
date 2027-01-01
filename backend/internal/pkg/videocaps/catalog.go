// Package videocaps shares verified video schemas between admission,
// scheduling and the creative canvas without depending on gateway services.
package videocaps

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
)

type VideoReferenceLimits struct {
	MultiShotsRequired             bool     `json:"multi_shots_required"`
	ImageSlots                     []string `json:"image_slots"`
	VideoSlots                     []string `json:"video_slots"`
	AudioSlots                     []string `json:"audio_slots"`
	RequiredSlots                  []string `json:"required_slots"`
	MaxImages                      int      `json:"max_images"`
	MaxTotal                       int      `json:"max_total"`
	MaxImagesWithVideo             int      `json:"max_images_with_video"`
	KeepOriginalSound              bool     `json:"keep_original_sound"`
	PreferMultiShots               bool     `json:"prefer_multi_shots"`
	DisableGeneratedAudioWithVideo bool     `json:"disable_generated_audio_with_video"`
}

// Verified model schemas, shared with the frontend. Keep mode-specific limits:
// image-to-video may inherit its aspect ratio from the first frame.
//
//go:embed video_capabilities.json
var videoCapabilitiesJSON []byte

type VideoCapabilities struct {
	HDR                  bool                  `json:"hdr,omitempty"`
	MotionLibrary        bool                  `json:"motion_library,omitempty"`
	Durations            []int                 `json:"durations"`
	Resolutions          []string              `json:"resolutions"`
	DefaultResolution    string                `json:"default_resolution"`
	Ratios               []string              `json:"ratios"`
	Modes                []string              `json:"modes"`
	Sound                bool                  `json:"sound"`
	AudioResolutions     []string              `json:"audio_resolutions"`
	NegativePrompt       bool                  `json:"negative_prompt"`
	CFGScale             bool                  `json:"cfg_scale"`
	PromptMax            int                   `json:"prompt_max"`
	ImageMaxBytes        int                   `json:"image_max_bytes"`
	ImageMinEdge         int                   `json:"image_min_edge"`
	ImageMinAspect       float64               `json:"image_min_aspect,omitempty"`
	ImageMaxAspect       float64               `json:"image_max_aspect,omitempty"`
	ImageMaxEdge         int                   `json:"image_max_edge,omitempty"`
	References           *VideoReferenceLimits `json:"references,omitempty"`
	MinReferences        int                   `json:"min_references,omitempty"`
	MaxVideos            int                   `json:"max_videos,omitempty"`
	MaxAudios            int                   `json:"max_audios,omitempty"`
	RequiresImageOrVideo bool                  `json:"requires_image_or_video,omitempty"`
	ReferenceCounts      []int                 `json:"reference_counts,omitempty"`
	NativeAudio          bool                  `json:"native_audio,omitempty"`    // Audio is always generated; sound=off cannot silence it.
	PromptOptional       bool                  `json:"prompt_optional,omitempty"` // An image-to-video prompt may be empty when a first frame is sent.
	MaxOutputs           int                   `json:"max_outputs,omitempty"`     // Largest video_count; zero means one output per request.
}

var videoCapabilities = func() map[string]map[string]VideoCapabilities {
	var result map[string]map[string]VideoCapabilities
	if err := json.Unmarshal(videoCapabilitiesJSON, &result); err != nil {
		panic(err)
	}
	return result
}()

func VideoCapabilityModelID(model string) string {
	id := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(model), "_", "-"))
	if id == "muse-video-2.0" {
		return "muse-video"
	}
	if strings.HasPrefix(id, "kling-") {
		id = strings.TrimPrefix(id, "kling-video-")
		id = strings.TrimPrefix(id, "kling-")
		id = strings.TrimPrefix(id, "v")
		id = strings.ReplaceAll(id, ".", "-")
		if id == "4-5" {
			id = "4-5-preview"
		}
		if id == "3" || id == "4" {
			id += "-0"
		}
		if id == "4-flash" {
			id = "4-0-flash"
		}
		if id == "3-omni" || id == "3-turbo" {
			id = "3-0-" + strings.TrimPrefix(id, "3-")
		}
		if id == "2-5-turbo" {
			id = "2-5"
		}
		return "kling-video-" + func() string {
			if id == "o1" {
				return id
			}
			return "v" + id
		}()
	}
	return id
}

func VideoStudioCapabilities(model string) map[string]VideoCapabilities {
	if IsFlowModel(model) {
		return FlowCapabilities(model)
	}
	return videoCapabilities[VideoCapabilityModelID(model)]
}

var flowModels = []string{"omni-1.2-flash", "veo-3.1-lite", "veo-3.1-fast", "veo-3.1-quality"}

func IsFlowModel(model string) bool { return slices.Contains(flowModels, model) }
func FlowModels() []string {
	ids := slices.Clone(flowModels)
	for _, id := range flowModels {
		ids = append(ids, id+"-extend")
	}
	return ids
}
func FlowCapabilities(model string) map[string]VideoCapabilities {
	if !IsFlowModel(model) {
		return nil
	}
	omni := model == "omni-1.2-flash"
	base := VideoCapabilities{Durations: []int{4, 6, 8}, Resolutions: []string{"720p"}, DefaultResolution: "720p", Ratios: []string{"16:9", "9:16"}, Modes: []string{}, AudioResolutions: []string{}, PromptMax: 4000, ImageMaxBytes: 10 << 20, ImageMinEdge: 64, ImageMaxEdge: 8192}
	if omni {
		base.Durations = []int{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
		base.Resolutions = []string{"720p", "360p"}
	}
	frames, ref, extend := base, base, base
	frames.References = &VideoReferenceLimits{ImageSlots: []string{"input", "tail_image"}, RequiredSlots: []string{"input"}, MaxImages: 2, MaxTotal: 2, VideoSlots: []string{}, AudioSlots: []string{}}
	ref.References = &VideoReferenceLimits{ImageSlots: []string{"image_1", "image_2", "image_3"}, RequiredSlots: []string{}, MaxImages: 3, MaxTotal: 3, VideoSlots: []string{}, AudioSlots: []string{}}
	if omni {
		frames.References.ImageSlots = []string{"input"}
		frames.References.MaxImages = 1
		frames.References.MaxTotal = 1
		extend.Durations = []int{3, 4, 5, 6, 7, 8, 9, 10}
	} else {
		frames.Durations = []int{4, 6}
		ref.Durations = []int{8}
		extend.Durations = []int{8}
	}
	caps := map[string]VideoCapabilities{"t2v": base, "i2v": frames, "extend": extend}
	if model != "veo-3.1-quality" {
		caps["reference"] = ref
	}
	return caps
}
