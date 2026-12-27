package service

import (
	"strings"

	"github.com/tidwall/gjson"
)

// Flow2API reports one delivery tier per generated raster image on the final
// Chat response. Never infer a charge from the prompt, requested n, reasoning,
// regular Markdown, or a resolution requested before an upscale fell back.
type flowChatImages struct {
	sizes  []string
	failed bool
}

func (f *flowChatImages) observe(payload []byte, upstreamModel string, stream bool, firstChoiceOnly bool) {
	if f.failed || !isAPIKeyCompatibleImageModel(upstreamModel) {
		return
	}
	if gjson.GetBytes(payload, "error").Type != gjson.Null {
		f.failed = true
		return
	}
	// A final frame is a complete snapshot. A replay or a following usage
	// chunk must never cause another charge.
	if len(f.sizes) != 0 {
		return
	}
	tiers := gjson.GetBytes(payload, "flow2api_image_sizes")
	if !tiers.IsArray() || !gjson.ValidBytes(payload) {
		return
	}
	var sizes []string
	for _, item := range tiers.Array() {
		switch tier := item.String(); tier {
		case ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K, ImageBillingSize8K:
			sizes = append(sizes, tier)
		default:
			return
		}
	}
	if len(sizes) == 0 {
		return
	}
	contentPath := "message.content"
	if stream {
		contentPath = "delta.content"
	}
	count, first := 0, 0
	choices := gjson.GetBytes(payload, "choices")
	if !choices.IsArray() {
		return
	}
	for i, choice := range choices.Array() {
		before := count
		if choice.Get("finish_reason").String() != "stop" {
			return
		}
		content := choice.Get(contentPath)
		if content.Type != gjson.String {
			return
		}
		for line := range strings.SplitSeq(content.Str, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			target, ok := strings.CutPrefix(line, "![Generated Image](")
			if !ok || !strings.HasSuffix(target, ")") {
				return
			}
			target = strings.TrimSuffix(target, ")")
			if !strings.HasPrefix(target, "https://") && !strings.HasPrefix(target, "http://") &&
				!strings.HasPrefix(target, "data:image/") {
				return
			}
			count++
		}
		if count == before {
			return
		}
		if i == 0 {
			first = count
		}
	}
	if count != len(sizes) {
		return
	}
	// Non-streaming Responses and Messages bridges only forward choices[0].
	if firstChoiceOnly {
		sizes = sizes[:first]
	}
	f.sizes = sizes
}

func (f flowChatImages) apply(result *OpenAIForwardResult) *OpenAIForwardResult {
	if !f.failed && len(f.sizes) > 0 && result.ImageCount == 0 && result.Usage.billingUsageTokens() == (UsageTokens{}) {
		result.flowChatImage = true
		result.ImageCount = len(f.sizes)
		result.ImageOutputSizes = f.sizes
	}
	return result
}
