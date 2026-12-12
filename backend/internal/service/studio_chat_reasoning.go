package service

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
)

// studioChatClaudeMaxTokens leaves Claude room to answer after adaptive
// thinking. Without an explicit limit the Anthropic conversion defaults to 8192
// tokens, and max-effort thinking alone can use all of them. Studio always
// streams, so the larger limit does not risk an HTTP timeout.
const studioChatClaudeMaxTokens = 64000

// StudioChatReasoningEffort selects the highest inference effort from the
// existing model catalog. Ultra is a Codex agent workflow, not a wire effort.
// Unknown/non-reasoning models retain their upstream defaults. The regular
// gateway still applies group policy and upstream compatibility conversions.
func StudioChatReasoningEffort(model string) string {
	canonical := strings.ToLower(lastOpenAIModelSegment(model))
	// Older GPT-5 and o-series models predate the xhigh effort level.
	for _, prefix := range []string{"o1", "o3", "o4-mini", "gpt-5", "gpt-5-mini", "gpt-5-nano", "gpt-5.1"} {
		if canonical == prefix || strings.HasPrefix(canonical, prefix+"-20") {
			return "high"
		}
	}
	if strings.HasPrefix(canonical, "gpt-5.1-") {
		return "high"
	}
	if strings.HasPrefix(canonical, "gemini-") && !strings.Contains(canonical, "image") {
		if strings.HasPrefix(canonical, "gemini-1.") || (strings.HasPrefix(canonical, "gemini-2.0-") && !strings.Contains(canonical, "thinking")) {
			return ""
		}
		return "high"
	}
	if strings.HasPrefix(canonical, "deepseek-") && !studioModelSupportsMaxEffort(canonical) {
		if canonical == "deepseek-chat" {
			return ""
		}
		return "high"
	}
	if studioModelSupportsMaxEffort(canonical) {
		return "max"
	}
	best, bestRank := "", 0
	for _, level := range newConfiguredCodexModelDescriptor(model).SupportedReasoningLevels {
		if rank, ok := reasoningEffortRank(level.Effort); ok && rank > bestRank {
			best, bestRank = level.Effort, rank
		}
	}
	return best
}

// studioModelSupportsMaxEffort reports known model families whose upstream
// reasoning scale has a distinct "max" level so Studio Chat does not send
// "max" to unknown or non-reasoning models.
func studioModelSupportsMaxEffort(model string) bool {
	if isOpenAIGPT6Model(model) || isOpenAIGPT56Model(model) {
		return true
	}

	normalized := strings.ToLower(lastOpenAIModelSegment(model))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	switch {
	case strings.HasPrefix(normalized, "deepseek-v4"), strings.HasPrefix(normalized, "deepseek-flash"):
		return true
	case strings.HasPrefix(normalized, "glm-"):
		return true
	case strings.HasPrefix(normalized, "kimi-"), strings.HasPrefix(normalized, "moonshot-"):
		return true
	case normalized == "k3" || strings.HasPrefix(normalized, "k3-") || strings.HasPrefix(normalized, "k3."):
		return true
	default:
		return false
	}
}

// ResolveStudioChatReasoningEffort validates an optional user-selected effort
// ("", "auto", "off", "low", "medium", "high", "max") and clamps it to what the
// target model supports so non-reasoning or pre-xhigh models do not fail upstream.
func ResolveStudioChatReasoningEffort(model, requested string) (string, bool) {
	mode := strings.ToLower(strings.TrimSpace(requested))
	maxEffort := StudioChatReasoningEffort(model)
	switch mode {
	case "", "auto":
		return maxEffort, true
	case "off", "none":
		return "", true
	case "low", "medium", "high":
		if maxEffort == "" {
			return "", true
		}
		return mode, true
	case "max":
		return maxEffort, true
	default:
		return "", false
	}
}

// StudioChatMaxTokens returns the max_tokens Studio chat sends for model, or 0
// to keep the gateway default. It covers the Claude models in the effort
// catalog, which all accept at least 64K output tokens. Output caps of other
// providers vary too widely for one value.
func StudioChatMaxTokens(model string) int {
	if len(claude.EffortLevelsForModel(model)) == 0 {
		return 0
	}
	return studioChatClaudeMaxTokens
}
