package domain

import (
	"strings"
)

// GPT-5.5 is retired from ChatGPT-backed Codex accounts. OpenAI API-key
// accounts remain eligible, so the decision is based on the upstream account,
// never on the key used by a client to call this gateway.
func IsRetiredOpenAISubscriptionModel(account *Account, upstreamModel string) bool {
	if account == nil || !account.IsOpenAI() {
		return false
	}
	// Setup tokens are inference-only ChatGPT credentials. Shadows inherit the
	// parent's OAuth scope and therefore follow the same retirement boundary.
	if account.Type != AccountTypeOAuth && account.Type != AccountTypeSetupToken && !account.IsShadow() {
		return false
	}
	model := CanonicalizeOpenAIModelAliasSpelling(upstreamModel)
	return model == "gpt-5.5" || strings.HasPrefix(model, "gpt-5.5-")
}

// Reuse Forward's single mapping step, including channel and compact-only
// targets. The normal mapping/snapshot policy remains the final support gate.
func SupportsOpenAIRequestModel(account *Account, requestedModel, routedModel string, requireCompact bool) bool {
	if account == nil {
		return false
	}
	if account.IsOpenAI() && (account.IsOAuth() || account.IsShadow()) {
		target := ResolveOpenAIAccountUpstreamModelForRequest(account, firstNonEmptyModel(routedModel, requestedModel), requireCompact)
		if IsRetiredOpenAISubscriptionModel(account, target) {
			return false
		}
	}
	return account.isModelMappingSupportedForRequest(requestedModel, routedModel)
}
