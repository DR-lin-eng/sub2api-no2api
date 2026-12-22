package domain

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai_compat"
)

type OpenAIEndpointCapability string

const (
	OpenAIEndpointCapabilityClientVideo     OpenAIEndpointCapability = "client_video_read"
	OpenAIEndpointCapabilityCodexVideoRead  OpenAIEndpointCapability = "codex_video_read"
	OpenAIEndpointCapabilityChatCompletions OpenAIEndpointCapability = "chat_completions"
	OpenAIEndpointCapabilityEmbeddings      OpenAIEndpointCapability = "embeddings"
	OpenAIEndpointCapabilityDecisions       OpenAIEndpointCapability = "decisions"
	OpenAIEndpointCapabilityAlphaSearch     OpenAIEndpointCapability = "alpha_search"
	OpenAIEndpointCapabilityLive            OpenAIEndpointCapability = "live"
	// OpenAIEndpointCapabilityGrokMediaGeneration keeps image/video generation
	// away from Grok accounts that are explicitly disabled or whose billing
	// entitlement probe was forbidden. Video status lookups intentionally do not
	// require this capability so already-submitted requests remain queryable.
	OpenAIEndpointCapabilityGrokMediaGeneration OpenAIEndpointCapability = "grok_media_generation"
	// OpenAIEndpointCapabilityMultimodalMediaGeneration keeps multimodal
	// accounts out of the text scheduling pool. Only image/video media
	// endpoints request this capability, so chat/responses/embeddings never
	// resolve to a multimodal account.
	OpenAIEndpointCapabilityMultimodalMediaGeneration OpenAIEndpointCapability = "multimodal_media_generation"
	// Native task creation must skip relay accounts before sticky selection
	// or slot acquisition. Existing tasks are pinned to their original owner.
	OpenAIEndpointCapabilityArkVideoGeneration OpenAIEndpointCapability = "ark_video_generation"
	OpenAIEndpointCapabilityThirdPartyVideo    OpenAIEndpointCapability = ThirdPartyVideoProtocol
	OpenAIEndpointCapabilityMultimodalImages   OpenAIEndpointCapability = "multimodal_images"
	// OpenAIEndpointCapabilityResponses 表示上游确实提供 /v1/responses 端点。
	// 与其他能力不同：支持状态来自 accounts.extra 的自动探测标记
	// （openai_responses_supported / openai_responses_mode），而非
	// credentials["openai_capabilities"] 配置集。用于必须保留 Responses 语义的
	// 请求，例如生图和原生远程压缩，避免在 forward 阶段降级为 Chat Completions。
	OpenAIEndpointCapabilityResponses OpenAIEndpointCapability = "responses"
	// OpenAIEndpointCapabilityResponsesOrForcedImageAPI is used only for
	// image-model requests received on /v1/responses. Besides regular Responses
	// accounts, it admits API-key accounts that explicitly force those requests
	// through their configured /v1/images/generations endpoint.
	OpenAIEndpointCapabilityResponsesOrForcedImageAPI OpenAIEndpointCapability = "responses_or_forced_image_api"
)

const OpenAIEndpointCapabilitiesCredentialKey = "openai_capabilities"

// GrokMediaEligibleExtraKey is an optional per-account override stored in
// accounts.extra. true forces media routing on, false disables it, and an
// absent/null value uses provider observations.
const GrokMediaEligibleExtraKey = "grok_media_eligible"

func (a *Account) SupportsOpenAIEndpointCapability(capability OpenAIEndpointCapability) bool {
	if a == nil {
		return false
	}
	if capability == "" {
		return true
	}
	if !a.IsOpenAICompatible() {
		return false
	}
	if a.IsGrok() {
		switch capability {
		case OpenAIEndpointCapabilityChatCompletions:
			return true
		case OpenAIEndpointCapabilityGrokMediaGeneration:
			eligible, reason := a.GrokMediaGenerationEligibility()
			// Unobserved OAuth accounts remain scheduler candidates only so the
			// request path can run the billing probe before forwarding. The
			// forwarding gate itself fails closed if that probe is unavailable or
			// cannot produce positive paid-entitlement evidence.
			return eligible || reason == "billing_unobserved"
		default:
			return false
		}
	}
	if a.IsMultimodal() {
		if capability == OpenAIEndpointCapabilityArkVideoGeneration {
			return a.IsArkMediaAccount()
		}
		// Multimodal accounts only serve media endpoints. Text endpoints are
		// gated at the route layer and must never resolve here.
		switch capability {
		case OpenAIEndpointCapabilityThirdPartyVideo:
			return a.IsThirdPartyVideoProvider()
		case OpenAIEndpointCapabilityMultimodalImages:
			return !a.IsThirdPartyVideoProvider()
		}
		return capability == OpenAIEndpointCapabilityMultimodalMediaGeneration
	}
	switch capability {
	case OpenAIEndpointCapabilityChatCompletions:
	case OpenAIEndpointCapabilityResponsesOrForcedImageAPI:
		if a.ForceOpenAIImageAPI() {
			return true
		}
		return a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityResponses)
	case OpenAIEndpointCapabilityClientVideo:
		return a.IsOpenAIApiKey() && !ShouldForwardOpenAIResponsesViaRawChatCompletions(a) && a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityResponses)
	case OpenAIEndpointCapabilityCodexVideoRead:
		hasPrincipal, _ := a.Extra[VideoReadPrincipalPresentKey].(bool)
		if a.IsShadow() || a.Platform != PlatformOpenAI {
			return false
		}
		switch a.Type {
		case AccountTypeOAuth:
			if a.IsOpenAIPersonalAccessToken() || a.IsOpenAIAgentIdentity() || a.IsOpenAISIWC() ||
				a.IsOpenAIPassthroughEnabled() || (!hasPrincipal && strings.TrimSpace(a.GetChatGPTAccountID()) == "") {
				return false
			}
			if override := a.CodexVideoReadBridgeOverride(); override != nil && !*override {
				return false
			}
		case AccountTypeAPIKey:
			// API Key accounts may relay video_read through their configured
			// Responses-compatible upstream, but only after an explicit account
			// opt-in. Channel/global bridge settings must never widen this path.
			override := a.CodexVideoReadBridgeOverride()
			if override == nil || !*override || !openai_compat.ShouldUseResponsesAPI(a.Extra) {
				return false
			}
		default:
			return false
		}
		capability = OpenAIEndpointCapabilityChatCompletions
	case OpenAIEndpointCapabilityLive:
		return a.Platform == PlatformOpenAI &&
			a.Type == AccountTypeOAuth &&
			!a.IsOpenAIPersonalAccessToken() &&
			!a.IsOpenAIAgentIdentity() && !a.IsOpenAISIWC()
	case OpenAIEndpointCapabilityResponses:
		// Responses 支持状态由 accounts.extra 的自动探测标记决定，而非
		// credentials 能力集。已探测确认不支持 /v1/responses 的 APIKey 上游
		// 必须排除——否则会在 forward 阶段被静默降级为 Chat Completions，
		// 无法完成生图（#4417）。未探测/OAuth 账号保留旧行为（不排除）。
		if a.Type == AccountTypeAPIKey && !openai_compat.ShouldUseResponsesAPI(a.Extra) {
			return false
		}
		// 支持 Responses 的上游同样需具备 chat 能力：复用下方 chat_completions
		// 配置集校验。
		capability = OpenAIEndpointCapabilityChatCompletions
	case OpenAIEndpointCapabilityAlphaSearch:
		// alpha/search 的转发按账号类型分流：OAuth/PAT 走
		// chatgpt.com/backend-api/codex/alpha/search，API key 走
		// {base_url}/v1/alpha/search（见 openAIAlphaSearchURL），两类账号
		// 都可承接独立搜索请求。上游不支持该端点时由转发层 failover 兜底。
		if a.Type != AccountTypeOAuth && a.Type != AccountTypeAPIKey {
			return false
		}
	case OpenAIEndpointCapabilityEmbeddings:
		if a.Type != AccountTypeAPIKey {
			return false
		}
	case OpenAIEndpointCapabilityDecisions:
		if a.Type != AccountTypeAPIKey {
			return false
		}
	default:
		return false
	}

	configured, found := a.openAIEndpointCapabilitySet()
	if !found {
		return true
	}
	return configured[string(capability)]
}

// GrokMediaGenerationEligibility reports whether a Grok account may receive
// new image/video generation requests. OAuth media fails closed unless billing
// observations provide positive paid-entitlement evidence. An explicit
// operator override takes precedence over probe data.
func (a *Account) GrokMediaGenerationEligibility() (bool, string) {
	if a == nil || !a.IsGrok() {
		return false, "not_grok"
	}
	if override, ok := grokMediaEligibilityOverride(a.Extra); ok {
		if override {
			return true, "override_enabled"
		}
		return false, "override_disabled"
	}
	if a.Type != AccountTypeOAuth {
		return true, "non_oauth"
	}

	billing, observed := grokBillingEligibilitySnapshotFromExtra(a.Extra)
	if !observed {
		return false, "billing_unobserved"
	}
	if billing.status == 403 || billing.weeklyStatus == 403 || billing.monthlyStatus == 403 {
		return false, "billing_forbidden"
	}
	if IsKnownGrokFreeAccount(a) {
		return false, "billing_free_tier"
	}
	if !billing.usageObserved && !billing.usedObserved && !(billing.monthlyLimitObserved && billing.monthlyLimitCents > 0) && strings.TrimSpace(billing.plan) == "" {
		return false, "billing_inconclusive"
	}
	return true, "eligible"
}

func grokMediaEligibilityOverride(extra map[string]any) (bool, bool) {
	if extra == nil {
		return false, false
	}
	raw, exists := extra[GrokMediaEligibleExtraKey]
	if !exists || raw == nil {
		return false, false
	}
	value, ok := raw.(bool)
	return value, ok
}

func (a *Account) openAIEndpointCapabilitySet() (map[string]bool, bool) {
	if a == nil || a.Credentials == nil {
		return nil, false
	}
	raw, found := a.Credentials[OpenAIEndpointCapabilitiesCredentialKey]
	if !found || raw == nil {
		return nil, false
	}

	result := make(map[string]bool)
	add := func(value string) {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" {
			return
		}
		result[value] = true
	}

	switch capabilities := raw.(type) {
	case []any:
		// An empty container is equivalent to an omitted probe result. Treating
		// it as an explicit empty capability set silently removes OAuth accounts
		// from ordinary text scheduling after imports or older upgrades.
		if len(capabilities) == 0 {
			return nil, false
		}
		for _, item := range capabilities {
			if value, ok := item.(string); ok {
				add(value)
			}
		}
	case []string:
		if len(capabilities) == 0 {
			return nil, false
		}
		for _, value := range capabilities {
			add(value)
		}
	case map[string]any:
		if len(capabilities) == 0 {
			return nil, false
		}
		for key, value := range capabilities {
			enabled, ok := value.(bool)
			if ok && enabled {
				add(key)
			}
		}
	case map[string]bool:
		if len(capabilities) == 0 {
			return nil, false
		}
		for key, enabled := range capabilities {
			if enabled {
				add(key)
			}
		}
	}

	return result, true
}

func (a *Account) SupportsOpenAIImageCapability(capability OpenAIImagesCapability) bool {
	if capability == "" {
		return true
	}
	if !a.IsOpenAI() {
		return false
	}
	switch capability {
	case OpenAIImagesCapabilityAPIKey:
		return a.Type == AccountTypeAPIKey
	case OpenAIImagesCapabilityBasic, OpenAIImagesCapabilityNative:
		return a.Type == AccountTypeOAuth || a.Type == AccountTypeAPIKey
	case OpenAIImagesCapabilityForcedAPI:
		return a.ForceOpenAIImageAPI()
	default:
		return true
	}
}
