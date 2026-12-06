package domain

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

func (a *Account) IsCline() bool { return a != nil && a.Platform == PlatformCline }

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
func (a *Account) ModelRoutedDefaultTestModel() string {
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
