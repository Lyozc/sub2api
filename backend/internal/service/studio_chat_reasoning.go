package service

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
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
	return ResolveStudioChatReasoningEffortForGroup(model, requested, nil)
}

// ResolveStudioChatReasoningEffortForGroup adapts Studio Chat's automatic
// default effort to the target group's reasoning ceiling and mapping rules so
// default "auto" chats never trigger 403 over-limit denials, while keeping
// explicit user selections untouched for normal policy enforcement.
func ResolveStudioChatReasoningEffortForGroup(model, requested string, group *Group) (string, bool) {
	mode := strings.ToLower(strings.TrimSpace(requested))
	maxEffort := StudioChatReasoningEffort(model)
	switch mode {
	case "", "auto":
		return studioChatAutoReasoningEffort(model, maxEffort, group), true
	case "off", "none":
		return studioChatOffReasoningEffort(model), true
	case "low", "high":
		if maxEffort == "" {
			return "", true
		}
		return mode, true
	case "medium":
		if maxEffort == "" {
			return "", true
		}
		if isThreeTierLowHighMaxModel(model) {
			return "high", true
		}
		return "medium", true
	case "max":
		return maxEffort, true
	default:
		return "", false
	}
}

func studioChatAutoReasoningEffort(model, maxEffort string, group *Group) string {
	if maxEffort == "" || group == nil {
		return maxEffort
	}
	if strings.TrimSpace(group.MaxReasoningEffort) == "" && len(group.ReasoningEffortMappings) == 0 {
		return maxEffort
	}
	ceilingRank, hasCeiling := reasoningEffortRank(maxEffort)
	if !hasCeiling {
		return maxEffort
	}
	groupMaxRank, hasGroupMax := reasoningEffortRank(group.MaxReasoningEffort)
	for _, cand := range []string{"max", "xhigh", "high", "medium", "low"} {
		candRank, ok := reasoningEffortRank(cand)
		if !ok || candRank > ceilingRank || !studioModelAllowsAutoCandidate(model, cand, maxEffort) {
			continue
		}
		effective := cand
		if mapped, hasMap := mapReasoningEffort(cand, group.ReasoningEffortMappings, model); hasMap {
			if isReasoningEffortMappingDeny(mapped) {
				continue
			}
			if mapped != "" {
				effective = mapped
			}
		}
		if hasGroupMax {
			if effRank, ok := reasoningEffortRank(effective); ok && effRank > groupMaxRank {
				continue
			}
		}
		return cand
	}
	return ""
}

func studioModelAllowsAutoCandidate(model, cand, modelCeiling string) bool {
	if cand == modelCeiling {
		return true
	}
	if cand == "medium" && isThreeTierLowHighMaxModel(model) {
		return false
	}
	if cand == "xhigh" {
		if len(claude.EffortLevelsForModel(model)) > 0 {
			for _, lvl := range claude.EffortLevelsForModel(model) {
				if lvl == "xhigh" {
					return true
				}
			}
			return false
		}
		normalized := strings.ReplaceAll(strings.ToLower(lastOpenAIModelSegment(model)), "_", "-")
		if strings.HasPrefix(normalized, "deepseek-") ||
			strings.HasPrefix(normalized, "gemini-") ||
			strings.HasPrefix(normalized, "kimi-") ||
			strings.HasPrefix(normalized, "moonshot-") ||
			normalized == "k3" || strings.HasPrefix(normalized, "k3-") || strings.HasPrefix(normalized, "k3.") {
			return false
		}
	}
	return true
}

func isThreeTierLowHighMaxModel(model string) bool {
	normalized := strings.ReplaceAll(strings.ToLower(lastOpenAIModelSegment(model)), "_", "-")
	return strings.HasPrefix(normalized, "deepseek-v4") ||
		strings.HasPrefix(normalized, "deepseek-flash") ||
		strings.HasPrefix(normalized, "k3.1-pro") ||
		strings.HasPrefix(normalized, "kimi-k3.1-pro")
}

func studioChatOffReasoningEffort(model string) string {
	if openai.IsGPT61TerraModelSpelling(model) || openai.IsGPT6SolOrLunaModelSpelling(model) {
		return "none"
	}
	if claude.IsSonnet55(model) || claude.IsHaiku55(model) {
		return "none"
	}
	if openai.GPT62ModelID(model) != "" || claude.IsOpus55(model) || claude.IsFable52(model) || claude.IsMythos52(model) {
		return "low"
	}
	normalized := strings.ReplaceAll(strings.ToLower(lastOpenAIModelSegment(model)), "_", "-")
	if (strings.HasPrefix(normalized, "gpt-5.1") || strings.HasPrefix(normalized, "gpt-5.2") || strings.HasPrefix(normalized, "gpt-5.4")) &&
		!strings.Contains(normalized, "-codex") && !strings.Contains(normalized, "-pro") {
		return "none"
	}
	if (strings.HasPrefix(normalized, "gemini-2.5") || strings.HasPrefix(normalized, "gemini-3")) &&
		!strings.Contains(normalized, "image") {
		return "none"
	}
	return ""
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
