package domain

import (
	"net/url"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/typesafe"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

func (a *Account) GetBaseURL() string {
	if a.Type != AccountTypeAPIKey {
		return ""
	}
	baseURL := a.GetCredential("base_url")
	if baseURL == "" {
		// TypeSafe keys must never fall back to the Anthropic host.
		if a.Platform == PlatformTypeSafe {
			return typesafe.DefaultBaseURL
		}
		return "https://api.anthropic.com"
	}
	if a.Platform == PlatformAntigravity {
		return strings.TrimRight(baseURL, "/") + "/antigravity"
	}
	return baseURL
}

// GetGeminiBaseURL 返回 Gemini 兼容端点的 base URL。
// Antigravity 平台的 APIKey 账号自动拼接 /antigravity。
func (a *Account) GetGeminiBaseURL(defaultBaseURL string) string {
	baseURL := strings.TrimSpace(a.GetCredential("base_url"))
	if baseURL == "" {
		return defaultBaseURL
	}
	if a.Platform == PlatformAntigravity && a.Type == AccountTypeAPIKey {
		return strings.TrimRight(baseURL, "/") + "/antigravity"
	}
	return baseURL
}

func (a *Account) GetAccountMode() string {
	if a == nil || !a.IsCNProvider() {
		return ""
	}
	switch mode := strings.TrimSpace(a.GetCredential("account_mode")); mode {
	case AccountModePayG, AccountModeCoding:
		return mode
	default:
		return AccountModePayG
	}
}

func (a *Account) IsCodingPlan() bool {
	return a.GetAccountMode() == AccountModeCoding
}

// GetAPIProtocol returns the pinned or adaptive upstream protocol for a
// multi-protocol API-key provider. OpenCode defaults to adaptive routing.
func (a *Account) GetAPIProtocol() string {
	if a == nil || !a.IsMultiProtocolAPIKey() {
		return APIProtocolChatCompletions
	}
	switch strings.TrimSpace(a.GetCredential("api_protocol")) {
	case APIProtocolAdaptive:
		return APIProtocolAdaptive
	case APIProtocolAnthropic:
		if a.providerSupportsAnthropic() {
			return APIProtocolAnthropic
		}
	case APIProtocolResponses:
		if a.SupportsNativeCNResponses() {
			return APIProtocolResponses
		}
	case APIProtocolChatCompletions:
		return APIProtocolChatCompletions
	}
	if a.RoutesProtocolByModel() || a.IsOllamaCloud() {
		return APIProtocolAdaptive
	}
	return APIProtocolChatCompletions
}

func (a *Account) SupportsNativeCNResponses() bool {
	if a == nil || a.Type != AccountTypeAPIKey {
		return false
	}
	switch a.Platform {
	case PlatformDeepseek, PlatformKimi, PlatformMiniMax, PlatformOpenCodeGo, PlatformCommandCode, PlatformOllamaCloud:
		return true
	default:
		return false
	}
}

func (a *Account) UsesNativeCNResponses() bool {
	if a == nil || !a.SupportsNativeCNResponses() {
		return false
	}
	switch a.GetAPIProtocol() {
	case APIProtocolResponses, APIProtocolAdaptive:
		return true
	default:
		return false
	}
}

func (a *Account) IsAnthropicProtocol() bool {
	return a.GetAPIProtocol() == APIProtocolAnthropic
}

func (a *Account) IsAdaptiveAPIProtocol() bool {
	return a.GetAPIProtocol() == APIProtocolAdaptive
}

func (a *Account) GetCNProtocolBaseURL(protocol string) string {
	if a == nil || !a.IsMultiProtocolAPIKey() {
		return ""
	}
	if a.IsAdaptiveAPIProtocol() {
		if baseURLs, ok := a.Credentials["api_base_urls"].(map[string]any); ok {
			if value, ok := baseURLs[protocol].(string); ok && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
		if protocol == APIProtocolChatCompletions || a.IsOllamaCloud() {
			if base := strings.TrimSpace(a.GetCredential("base_url")); base != "" {
				return base
			}
		}
	}
	return a.defaultCNProtocolBaseURL(protocol)
}

func (a *Account) defaultCNProtocolBaseURL(protocol string) string {
	switch protocol {
	case APIProtocolAnthropic:
		switch a.Platform {
		case PlatformOllamaCloud:
			return DefaultOllamaCloudAnthropicBaseURL
		case PlatformKimi:
			if a.GetAccountMode() == AccountModeCoding {
				return DefaultKimiCodingAnthropicBaseURL
			}
			return DefaultKimiPayGAnthropicBaseURL
		case PlatformZhipu:
			return DefaultZhipuAnthropicBaseURL
		case PlatformDeepseek:
			return DefaultDeepseekAnthropicBaseURL
		case PlatformMiniMax:
			return DefaultMiniMaxAnthropicBaseURL
		case PlatformOpenCodeGo:
			return a.openCodeDefaultAnthropicBaseURL()
		case PlatformCommandCode:
			return DefaultCommandCodeAnthropicBaseURL
		}
	case APIProtocolChatCompletions, APIProtocolResponses:
		switch a.Platform {
		case PlatformOllamaCloud:
			return DefaultOllamaCloudBaseURL
		case PlatformKimi:
			if a.GetAccountMode() == AccountModeCoding {
				return DefaultKimiCodingBaseURL
			}
			return DefaultKimiPayGBaseURL
		case PlatformZhipu:
			if a.GetAccountMode() == AccountModeCoding {
				return DefaultZhipuCodingBaseURL
			}
			return DefaultZhipuPayGBaseURL
		case PlatformDeepseek:
			return DefaultDeepseekBaseURL
		case PlatformMiniMax:
			return DefaultMiniMaxBaseURL
		case PlatformOpenCodeGo:
			return a.openCodeDefaultChatBaseURL()
		case PlatformCommandCode:
			return DefaultCommandCodeBaseURL
		case PlatformCline:
			if protocol == APIProtocolChatCompletions {
				return DefaultClineBaseURL
			}
		}
	}
	return ""
}

func (a *Account) GetAnthropicProtocolBaseURL() string {
	if a == nil || (!a.IsAnthropicProtocol() && !a.IsAdaptiveAPIProtocol()) {
		return ""
	}
	if a.IsAdaptiveAPIProtocol() {
		return a.GetCNProtocolBaseURL(APIProtocolAnthropic)
	}
	if a.Type == AccountTypeAPIKey {
		if base := strings.TrimSpace(a.GetCredential("base_url")); base != "" {
			return base
		}
	}
	return a.defaultCNProtocolBaseURL(APIProtocolAnthropic)
}

func (a *Account) GetOpenAIFormatBaseURL() string {
	if a == nil || !a.IsAnthropicProtocol() {
		return a.GetOpenAIBaseURL()
	}
	return a.defaultCNProtocolBaseURL(APIProtocolChatCompletions)
}

func (a *Account) GetCNAPIKey() string {
	if a == nil || !a.IsMultiProtocolAPIKey() {
		return ""
	}
	return a.GetCredential("api_key")
}

func (a *Account) GetCodingPlanProvider() string {
	if a == nil {
		return ""
	}
	if a.IsOpenCodeGoPlan() {
		return PlatformOpenCodeGo
	}
	if a.GetAccountMode() != AccountModeCoding {
		return ""
	}
	baseURL := strings.ToLower(a.GetOpenAIBaseURL())
	switch {
	case isKimiCodingBaseURL(a.GetOpenAIBaseURL()):
		return PlatformKimi
	case strings.Contains(baseURL, "bigmodel.cn"), strings.Contains(baseURL, "api.z.ai"):
		return PlatformZhipu
	case IsMiniMaxCNBaseURL(baseURL), strings.Contains(baseURL, "minimax.io"), strings.Contains(baseURL, "minimaxi.com"), strings.Contains(baseURL, "minimax.com"):
		return PlatformMiniMax
	default:
		return ""
	}
}

func IsMiniMaxCNBaseURL(baseURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || parsed.Scheme != "https" || parsed.User != nil {
		return false
	}
	host := strings.ToLower(parsed.Host)
	return host == "api.minimax.cn" || host == "api.minimax.cn:443"
}

func isKimiCodingBaseURL(baseURL string) bool {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Opaque != "" ||
		parsed.RawQuery != "" || parsed.ForceQuery || strings.Contains(baseURL, "#") {
		return false
	}
	host := strings.ToLower(parsed.Host)
	if host != "api.kimi.com" && host != "api.kimi.ai" && host != "api.kimi.com:443" && host != "api.kimi.ai:443" {
		return false
	}
	switch parsed.EscapedPath() {
	case "/coding", "/coding/", "/coding/v1", "/coding/v1/":
		return true
	default:
		return false
	}
}

// GetGrokBaseURL selects the upstream used by Grok text and Responses traffic.
// Grok media traffic has a different transport contract and must use
// GetGrokMediaBaseURL instead.
//
// The stored base_url only rewrites forwarding endpoints. Credential lifecycle
// traffic (OAuth authorization and token refresh) always uses the official
// auth endpoints regardless of this value.
func (a *Account) GetGrokBaseURL() string {
	if !a.IsGrok() {
		return ""
	}
	baseURL := strings.TrimSpace(a.GetCredential("base_url"))
	if a.IsGrokOAuth() {
		// Operators switch subscription traffic between the official CLI
		// gateway, the official/regional API hosts and third-party relays
		// (individual endpoints go down from time to time), so a stored
		// value is always honored as-is. Only empty or unparseable values
		// fall back to the default CLI gateway.
		if baseURL == "" || !xai.IsParseableBaseURL(baseURL) {
			return xai.DefaultCLIBaseURL
		}
		return baseURL
	}
	if baseURL != "" {
		return baseURL
	}
	return xai.DefaultBaseURL
}

// GetGrokMediaBaseURL selects the upstream used by Grok Imagine APIs.
// The subscription CLI gateway enforces a small request-body limit that
// rejects large Base64 media payloads, so OAuth media leaves for api.x.ai
// whenever text traffic resolves to the CLI gateway. Every other manually
// selected endpoint (official/regional API hosts or custom relays) serves
// media as-is.
func (a *Account) GetGrokMediaBaseURL() string {
	if !a.IsGrok() {
		return ""
	}
	baseURL := a.GetGrokBaseURL()
	if a.IsGrokOAuth() && IsGrokCLIProxyTarget(baseURL) {
		return xai.DefaultBaseURL
	}
	return baseURL
}

// GetMultimodalBaseURL never infers a provider from a key or model name.
// The editor saves the explicitly selected official or custom endpoint.
func (a *Account) GetMultimodalBaseURL() string {
	if a == nil || !a.IsMultimodal() {
		return ""
	}
	return strings.TrimSpace(a.GetCredential("base_url"))
}

const ThirdPartyVideoProtocol = mediaprotocol.ThirdPartyVideo

func (a *Account) IsThirdPartyVideoProvider() bool {
	return a.IsMultimodal() && a.Type == AccountTypeAPIKey && strings.TrimSpace(a.GetCredential("media_protocol")) == ThirdPartyVideoProtocol
}

func (a *Account) IsArkMediaAccount() bool {
	return a.IsMultimodal() && a.Type == AccountTypeAPIKey &&
		strings.TrimSpace(a.GetCredential("media_protocol")) == mediaprotocol.ArkProtocol
}

// SeedanceModelDefaults is a display fallback, never a routing restriction.
func (a *Account) SeedanceModelDefaults() []string {
	if !a.IsArkMediaAccount() || a.HasExplicitModelMapping() {
		return nil
	}
	return mediaprotocol.SeedanceModels(a.GetMultimodalBaseURL())
}

func (a *Account) GetGrokAccessToken() string {
	if !a.IsGrok() {
		return ""
	}
	return a.GetCredential("access_token")
}

func (a *Account) GetGrokRefreshToken() string {
	if !a.IsGrokOAuth() {
		return ""
	}
	return a.GetCredential("refresh_token")
}

func (a *Account) RequiresOpenAIProtocolChain() bool {
	return a != nil && a.IsMultiProtocolAPIKey() && a.IsAdaptiveAPIProtocol() &&
		(a.RoutesProtocolByModel() || strings.TrimSpace(a.GetAnthropicProtocolBaseURL()) == "")
}
