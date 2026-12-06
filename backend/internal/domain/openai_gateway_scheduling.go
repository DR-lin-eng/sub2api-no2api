package domain

import (
	"strings"
)

// resolveOpenAIAccountUpstreamModelForRequest mirrors Forward's model chain so
// upstream channel restrictions evaluate the model that will actually be sent.
func ResolveOpenAIAccountUpstreamModelForRequest(account *Account, requestedModel string, requireCompact bool) string {
	// Raw Chat Completions fallback runs before passthrough and never applies
	// compact_model_mapping, even if the passthrough flag is also present.
	if ShouldForwardOpenAIResponsesViaRawChatCompletions(account) {
		upstreamModel := ResolveOpenAIForwardModel(account, requestedModel, "")
		return NormalizeOpenAIModelForUpstream(account, upstreamModel)
	}

	// Passthrough preserves the channel-mapped body model. The explicit Codex
	// continuation bundle disables passthrough in Forward, so keep that local
	// invariant here as well.
	if account != nil && account.IsOpenAIPassthroughEnabled() && !account.IsCodexPrewarmContinuationEnabled() {
		upstreamModel := strings.TrimSpace(requestedModel)
		if upstreamModel == "" {
			return ""
		}
		if requireCompact {
			return ResolveOpenAICompactForwardModel(account, upstreamModel)
		}
		return upstreamModel
	}

	upstreamModel := ResolveOpenAIForwardModel(account, requestedModel, "")
	if upstreamModel == "" {
		return ""
	}
	if requireCompact {
		compactModel := ResolveOpenAICompactForwardModel(account, upstreamModel)
		if compactModel != upstreamModel {
			return compactModel
		}
	}
	return NormalizeOpenAIModelForUpstream(account, upstreamModel)
}
