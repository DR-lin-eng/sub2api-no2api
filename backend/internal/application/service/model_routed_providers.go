package service

import "strings"

// Command Code Provider API (https://commandcode.ai/docs/provider) and Cline API
// (https://docs.cline.bot/api/overview) are multi-model aggregators served by
// the same model-routed owner as OpenCode: one API key, the upstream protocol
// is chosen per model through protocol_rules (account rules first, then the
// built-in table below). Model IDs may carry a vendor prefix and are forwarded
// unchanged.

const (
	// DefaultCommandCodeBaseURL serves /chat/completions, /responses and /models.
	DefaultCommandCodeBaseURL = "https://api.commandcode.ai/provider/v1"
	// DefaultCommandCodeAnthropicBaseURL serves /v1/messages (Claude models only).
	DefaultCommandCodeAnthropicBaseURL = "https://api.commandcode.ai/provider"
	// DefaultClineBaseURL only serves Chat Completions and the model list.
	DefaultClineBaseURL = "https://api.cline.bot/api/v1"

	DefaultCommandCodeTestModel = "deepseek/deepseek-v4-flash"
	DefaultClineTestModel       = "deepseek/deepseek-v4-flash"
)

// DefaultCommandCodeModelIDs is the offline model list used before the first
// upstream /models sync; synced account metadata takes priority.
func DefaultCommandCodeModelIDs() []string {
	return []string{"claude-sonnet-4-6", "gpt-5.5", "deepseek/deepseek-v4-flash", "deepseek/deepseek-v4-pro"}
}

// DefaultClineModelIDs is the offline Cline model list (Chat Completions only).
func DefaultClineModelIDs() []string {
	return []string{"deepseek/deepseek-v4-flash", "deepseek/deepseek-v4-pro", "anthropic/claude-sonnet-4.6"}
}

// DefaultCommandCodeProtocolRules: Claude is only offered on Anthropic
// Messages, GPT on Responses; other models are guaranteed on Chat Completions.
func DefaultCommandCodeProtocolRules() []OpenCodeGoProtocolRule {
	return []OpenCodeGoProtocolRule{
		{Pattern: "claude-*", Protocol: APIProtocolAnthropic},
		{Pattern: "anthropic/claude-*", Protocol: APIProtocolAnthropic},
		{Pattern: "gpt-*", Protocol: APIProtocolResponses},
		{Pattern: "openai/gpt-*", Protocol: APIProtocolResponses},
	}
}

func (a *Account) IsCommandCode() bool { return a != nil && a.Platform == PlatformCommandCode }
func (a *Account) IsCline() bool       { return a != nil && a.Platform == PlatformCline }

// RoutesProtocolByModel reports whether the account chooses its upstream
// protocol per model (OpenCode, Command Code, Cline).
func (a *Account) RoutesProtocolByModel() bool {
	return a != nil && IsModelRoutedProvider(a.Platform)
}

func (a *Account) defaultModelRoutedProtocolRules() []OpenCodeGoProtocolRule {
	switch {
	case a.IsOpenCodeGo():
		return defaultOpenCodeProtocolRules(a.GetOpenCodeAccountMode())
	case a.IsCommandCode():
		return DefaultCommandCodeProtocolRules()
	default:
		return nil
	}
}

// providerSupportsAnthropic reports whether the provider has a native
// Anthropic Messages endpoint. Cline only offers Chat Completions.
func (a *Account) providerSupportsAnthropic() bool {
	return a != nil && !a.IsCline()
}

// clampModelRoutedProtocol keeps rule results for providers with native
// Anthropic and Responses endpoints and maps Cline, which only offers Chat
// Completions, onto that protocol so a misconfigured rule never targets a
// missing endpoint.
func (a *Account) clampModelRoutedProtocol(protocol string) string {
	if a.IsCline() {
		return APIProtocolChatCompletions
	}
	return protocol
}

// modelRoutedDefaultTestModel returns the admin connection-test fallback.
func (a *Account) modelRoutedDefaultTestModel() string {
	switch {
	case a.IsOpenCodeGo():
		return DefaultOpenCodeGoTestModel
	case a.IsCommandCode():
		return DefaultCommandCodeTestModel
	case a.IsCline():
		return DefaultClineTestModel
	default:
		return ""
	}
}

// ModelRoutedProviderLabel is the human label used in model-routed errors.
func ModelRoutedProviderLabel(platform string) string {
	switch strings.TrimSpace(platform) {
	case PlatformCommandCode:
		return "Command Code"
	case PlatformCline:
		return "Cline"
	default:
		return "OpenCode"
	}
}
