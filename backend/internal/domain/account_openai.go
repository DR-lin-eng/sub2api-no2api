package domain

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/google/uuid"
)

const OpenAILongContextBillingEnabledKey = "openai_long_context_billing_enabled"

const OpenAIIgnoreDefaultServiceTierDowngradeExtraKey = "openai_ignore_default_service_tier_downgrade"

// CodexPrewarmContinuationExtraKey enables the account-level Codex WSv2
// empty-prewarm + developer-role continuation flow. It also opts the account
// out of this service's local Codex 5h/7d usage-window auto-pause gate so the
// continuation request is still forwarded upstream.
const CodexPrewarmContinuationExtraKey = "codex_prewarm_continuation_enabled"

// ExcelBPSEnabledExtraKey enables the account-scoped Excel/Basispoints bridge.
// The bridge is deliberately limited to ordinary OpenAI OAuth accounts; API
// keys, shadow accounts, PATs and agent-identity credentials keep the normal
// Responses path.
const ExcelBPSEnabledExtraKey = "excel_bps_enabled"

// CodexVirtualClientKeyExtraKey stores the stable virtual-client namespace
// used by A/B identity and TLS profile assignment. It is intentionally not a
// credential: a shadow account may carry the parent's principal namespace here
// without receiving the parent's access/refresh token.
const CodexVirtualClientKeyExtraKey = "codex_virtual_client_key"

// CodexContextWindowIDExtraKey stores the account-scoped context window UUID
// used by full Codex simulation. It is generated once with crypto-random
// entropy and then persisted in Account.Extra so every request for this
// account presents the same context window identity.
const CodexContextWindowIDExtraKey = "codex_context_window_id"

// CodexThinkingTagNormalizationExtraKey enables conversion of a complete
// leading <thinking>...</thinking> block returned as ordinary Chat
// Completions content into a Responses reasoning item. It is deliberately
// opt-in because malformed or provider-specific tags must remain visible.
const CodexThinkingTagNormalizationExtraKey = "codex_thinking_tag_normalization_enabled"

const (
	OpenAIAuthModePersonalAccessToken = "personalAccessToken"
	OpenAIAuthModeCredentialKey       = "auth_mode"
	OpenAIAuthModeLegacyCredentialKey = "openai_auth_mode"
)

func IsOpenAIPersonalAccessTokenAuthMode(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "personalaccesstoken", "personal_access_token":
		return true
	default:
		return false
	}
}

func (a *Account) IsOpenAI() bool {
	return a.Platform == PlatformOpenAI
}

func (a *Account) IsOpenAILongContextBillingEnabled() bool {
	if a == nil || !a.IsOpenAI() || a.Extra == nil {
		return false
	}
	enabled, ok := a.Extra[OpenAILongContextBillingEnabledKey].(bool)
	return ok && enabled
}

// IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled opts a custom OpenAI API-key
// relay into treating a terminal service_tier="default" echo as non-authoritative.
// Direct OpenAI API accounts and malformed configuration remain fail-closed.
func (a *Account) IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled() bool {
	if a == nil || !a.IsOpenAIApiKey() || a.Extra == nil {
		return false
	}
	enabled, ok := a.Extra[OpenAIIgnoreDefaultServiceTierDowngradeExtraKey].(bool)
	if !ok || !enabled {
		return false
	}
	return IsCustomOpenAIServiceTierEndpoint(a.GetOpenAIBaseURL())
}

func IsCustomOpenAIServiceTierEndpoint(raw string) bool {
	endpoint, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (!strings.EqualFold(endpoint.Scheme, "https") && !strings.EqualFold(endpoint.Scheme, "http")) {
		return false
	}
	host := strings.TrimSuffix(endpoint.Hostname(), ".")
	return host != "" && !strings.EqualFold(host, "api.openai.com")
}

func (a *Account) IgnoresOpenAIDefaultServiceTierDowngrade() bool {
	if a == nil {
		return false
	}
	return (a.IsOpenAI() && a.IsOAuth()) ||
		a.IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled()
}

// UsesOpenAICodexProtocol is limited to inference. Setup tokens have no
// refresh, management, image or automatic credit redemption authority.
func (a *Account) UsesOpenAICodexProtocol() bool {
	return a != nil && a.IsOpenAI() && a.IsOAuth()
}

func (a *Account) IsOpenAIOAuth() bool {
	return a.IsOpenAI() && a.Type == AccountTypeOAuth
}

// IsExcelBPSEnabled reports whether this account may use the Excel/BPS
// Responses transport. A legacy upstream key is accepted for read compatibility
// but all new writes use ExcelBPSEnabledExtraKey.
func (a *Account) IsExcelBPSEligible() bool {
	return a != nil && a.IsOpenAIOAuth() && !a.IsShadow() && !a.IsOpenAIAgentIdentity() && !a.IsOpenAIPersonalAccessToken() && !a.IsOpenAISIWC()
}

func (a *Account) IsExcelBPSEnabled() bool {
	if !a.IsExcelBPSEligible() || a.Extra == nil {
		return false
	}
	if enabled, ok := a.Extra[ExcelBPSEnabledExtraKey].(bool); ok {
		return enabled
	}
	legacy, _ := a.Extra["openai_excel_bps"].(bool)
	return legacy
}

// IsCodexPrewarmContinuationEnabled reports whether this OpenAI OAuth account
// should use the opt-in Codex continuation bundle: empty generate=false
// prewarm, native-history developer roles, and request header overrides.
// The system force switch overrides account values. Otherwise missing or
// non-boolean values remain opt-out.
func (a *Account) IsCodexPrewarmContinuationEnabled() bool {
	if a == nil || !a.IsOpenAIOAuth() {
		return false
	}
	if codexsimulation.PrewarmContinuationEnabled() {
		return true
	}
	if a.Extra == nil {
		return false
	}
	enabled, ok := a.Extra[CodexPrewarmContinuationExtraKey].(bool)
	return ok && enabled
}

// IsCodexThinkingTagNormalizationEnabled reports whether the narrow legacy
// thinking-tag compatibility path is enabled for this OpenAI API-key account.
// The Responses -> Chat Completions fallback is API-key-only; keeping this
// boundary here prevents the setting from being advertised or applied on
// native OAuth/Responses paths where it cannot affect the wire format.
func (a *Account) IsCodexThinkingTagNormalizationEnabled() bool {
	if a == nil || !a.IsOpenAI() || a.Type != AccountTypeAPIKey || a.Extra == nil {
		return false
	}
	enabled, ok := a.Extra[CodexThinkingTagNormalizationExtraKey].(bool)
	return ok && enabled
}

// BypassesLocalOpenAI429SchedulingBlocks reports whether this account keeps
// participating in local scheduling after an upstream 429. The failure still
// feeds scheduler health statistics; this only prevents hard local exclusion.
func (a *Account) BypassesLocalOpenAI429SchedulingBlocks() bool {
	return a.IsCodexPrewarmContinuationEnabled()
}

func (a *Account) BypassesLocalOpenAI429TempUnschedulable() bool {
	return a.BypassesLocalOpenAI429SchedulingBlocks() &&
		tempUnschedulableReasonHasStatusCode(a.TempUnschedulableReason, 429)
}

func (a *Account) IsOpenAIChatGPTSubscription() bool {
	if !a.IsOpenAIOAuth() {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(a.GetCredential("plan_type"))) {
	case "", "free", "abnormal":
		return false
	default:
		return true
	}
}

func (a *Account) IsOpenAIPersonalAccessToken() bool {
	if !a.IsOpenAIOAuth() {
		return false
	}
	return IsOpenAIPersonalAccessTokenAuthMode(a.GetCredential(OpenAIAuthModeCredentialKey)) ||
		IsOpenAIPersonalAccessTokenAuthMode(a.GetCredential(OpenAIAuthModeLegacyCredentialKey))
}

func (a *Account) IsOpenAIApiKey() bool {
	return a.IsOpenAI() && a.Type == AccountTypeAPIKey
}

func (a *Account) GetOpenAIBaseURL() string {
	if a == nil || (!a.IsOpenAI() && !a.IsMultiProtocolAPIKey() && !a.IsMultimodal()) {
		return ""
	}
	if a.IsMultiProtocolAPIKey() && a.IsAdaptiveAPIProtocol() {
		if baseURLs, ok := a.Credentials["api_base_urls"].(map[string]any); ok {
			if baseURL, ok := baseURLs[APIProtocolChatCompletions].(string); ok && strings.TrimSpace(baseURL) != "" {
				return strings.TrimSpace(baseURL)
			}
		}
	}
	if a.Type == AccountTypeAPIKey {
		baseURL := strings.TrimSpace(a.GetCredential("base_url"))
		if baseURL != "" {
			return baseURL
		}
	}
	switch a.Platform {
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
	case PlatformOllamaCloud:
		return DefaultOllamaCloudBaseURL
	case PlatformOpenCodeGo:
		return a.openCodeDefaultChatBaseURL()
	case PlatformCommandCode:
		return DefaultCommandCodeBaseURL
	case PlatformCline:
		return DefaultClineBaseURL
	case PlatformMultimodal:
		return a.GetMultimodalBaseURL()
	default:
		return "https://api.openai.com"
	}
}

func (a *Account) GetOpenAIAccessToken() string {
	if !a.IsOpenAI() {
		return ""
	}
	return a.GetCredential("access_token")
}

func (a *Account) GetOpenAIRefreshToken() string {
	if !a.IsOpenAIOAuth() {
		return ""
	}
	return a.GetCredential("refresh_token")
}

func (a *Account) GetOpenAIIDToken() string {
	if !a.IsOpenAIOAuth() {
		return ""
	}
	return a.GetCredential("id_token")
}

func (a *Account) GetOpenAIApiKey() string {
	if !a.IsOpenAIApiKey() {
		return ""
	}
	return a.GetCredential("api_key")
}

func (a *Account) GetOpenAIProtocolAPIKey() string {
	if a == nil || a.Type != AccountTypeAPIKey || (!a.IsOpenAI() && !a.IsMultiProtocolAPIKey() && !a.IsMultimodal()) {
		return ""
	}
	return a.GetCredential("api_key")
}

func (a *Account) GetOpenAIUserAgent() string {
	if !a.IsOpenAI() {
		return ""
	}
	return a.GetCredential("user_agent")
}

func (a *Account) GetChatGPTAccountID() string {
	if !a.UsesOpenAICodexProtocol() {
		return ""
	}
	return a.GetCredential("chatgpt_account_id")
}

// CodexVirtualClientKey returns the stable namespace shared by all wire-level
// Codex identity and transport decisions. Explicitly persisted shadow keys win,
// then the upstream ChatGPT account id, then a parent-account namespace, and
// finally the local account id when no upstream principal exists.
func (a *Account) CodexVirtualClientKey() string {
	if a == nil {
		return ""
	}
	if value := strings.TrimSpace(a.GetExtraString(CodexVirtualClientKeyExtraKey)); value != "" {
		return value
	}
	if value := strings.TrimSpace(a.GetCredential("chatgpt_account_id")); value != "" {
		return "chatgpt:" + value
	}
	if value := strings.TrimSpace(a.GetOpenAIDeviceID()); value != "" {
		return "device:" + value
	}
	if a.ParentAccountID != nil {
		return "parent:" + strconv.FormatInt(*a.ParentAccountID, 10)
	}
	return "local:" + strconv.FormatInt(a.ID, 10)
}

func (a *Account) IsChatGPTAccountFedRAMP() bool {
	if !a.UsesOpenAICodexProtocol() || a.Credentials == nil {
		return false
	}
	v, ok := a.Credentials["chatgpt_account_is_fedramp"]
	if !ok || v == nil {
		return false
	}
	switch value := v.(type) {
	case bool:
		return value
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		return err == nil && parsed
	case json.Number:
		parsed, err := strconv.ParseBool(value.String())
		return err == nil && parsed
	case float64:
		return value != 0
	case int:
		return value != 0
	case int64:
		return value != 0
	default:
		return false
	}
}

func (a *Account) GetOpenAIDeviceID() string {
	if !a.IsOpenAIOAuth() {
		return ""
	}
	return strings.TrimSpace(a.GetExtraString("openai_device_id"))
}

func (a *Account) GetOpenAISessionID() string {
	if !a.IsOpenAIOAuth() {
		return ""
	}
	return strings.TrimSpace(a.GetExtraString("openai_session_id"))
}

// GetCodexContextWindowID returns the validated account-scoped context window
// identity. Invalid or legacy values are treated as missing and healed by
// EnsureCodexContextWindowID.
func (a *Account) GetCodexContextWindowID() string {
	if a == nil || !a.IsOpenAIOAuth() {
		return ""
	}
	value := strings.TrimSpace(a.GetExtraString(CodexContextWindowIDExtraKey))
	parsed, err := uuid.Parse(value)
	if err != nil || parsed == uuid.Nil {
		return ""
	}
	return parsed.String()
}

// EnsureCodexContextWindowID lazily creates the account-scoped context window
// identity. Callers must persist the resulting Extra field when the account
// came from durable storage; subsequent calls reuse the same value.
func (a *Account) EnsureCodexContextWindowID() string {
	if a == nil || !a.IsOpenAIOAuth() {
		return ""
	}
	if existing := a.GetCodexContextWindowID(); existing != "" {
		return existing
	}
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	if a.Extra == nil {
		a.Extra = make(map[string]any)
	}
	a.Extra[CodexContextWindowIDExtraKey] = id.String()
	return id.String()
}

func (a *Account) GetChatGPTUserID() string {
	if !a.UsesOpenAICodexProtocol() {
		return ""
	}
	return a.GetCredential("chatgpt_user_id")
}

func (a *Account) GetOpenAIOrganizationID() string {
	if !a.IsOpenAIOAuth() {
		return ""
	}
	return a.GetCredential("organization_id")
}

func (a *Account) GetOpenAITokenExpiresAt() *time.Time {
	if !a.IsOpenAIOAuth() {
		return nil
	}
	return a.GetCredentialAsTime("expires_at")
}

func (a *Account) IsOpenAITokenExpired() bool {
	expiresAt := a.GetOpenAITokenExpiresAt()
	if expiresAt == nil {
		return false
	}
	return time.Now().Add(60 * time.Second).After(*expiresAt)
}

// IsOpenAIPassthroughEnabled 返回 OpenAI 账号是否启用"自动透传（仅替换认证）"。
//
// 新字段：accounts.extra.openai_passthrough。
// 兼容字段：accounts.extra.openai_oauth_passthrough（历史 OAuth 开关）。
// 字段缺失或类型不正确时，按 false（关闭）处理。
func (a *Account) IsOpenAIPassthroughEnabled() bool {
	if a == nil || !a.IsOpenAI() || a.Extra == nil {
		return false
	}
	if enabled, ok := a.Extra["openai_passthrough"].(bool); ok {
		return enabled
	}
	if enabled, ok := a.Extra["openai_oauth_passthrough"].(bool); ok {
		return enabled
	}
	return false
}

// IsOpenAIResponsesWebSocketV2Enabled 返回 OpenAI 账号是否开启 Responses WebSocket v2。
//
// 分类型新字段：
// - OAuth 账号：accounts.extra.openai_oauth_responses_websockets_v2_enabled
// - API Key 账号：accounts.extra.openai_apikey_responses_websockets_v2_enabled
//
// 兼容字段：
// - accounts.extra.responses_websockets_v2_enabled
// - accounts.extra.openai_ws_enabled（历史开关）
//
// 优先级：
// 1. 按账号类型读取分类型字段
// 2. 分类型字段缺失时，回退兼容字段
func (a *Account) IsOpenAIResponsesWebSocketV2Enabled() bool {
	if a == nil || !a.IsOpenAI() || a.Extra == nil {
		return false
	}
	if a.IsOpenAIOAuth() {
		if enabled, ok := a.Extra["openai_oauth_responses_websockets_v2_enabled"].(bool); ok {
			return enabled
		}
	}
	if a.IsOpenAIApiKey() {
		if enabled, ok := a.Extra["openai_apikey_responses_websockets_v2_enabled"].(bool); ok {
			return enabled
		}
	}
	if enabled, ok := a.Extra["responses_websockets_v2_enabled"].(bool); ok {
		return enabled
	}
	if enabled, ok := a.Extra["openai_ws_enabled"].(bool); ok {
		return enabled
	}
	return false
}

const (
	OpenAIWSIngressModeOff         = "off"
	OpenAIWSIngressModeShared      = "shared"
	OpenAIWSIngressModeDedicated   = "dedicated"
	OpenAIWSIngressModeCtxPool     = "ctx_pool"
	OpenAIWSIngressModePassthrough = "passthrough"
	OpenAIWSIngressModeHTTPBridge  = "http_bridge"
)

func normalizeOpenAIWSIngressMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case OpenAIWSIngressModeOff:
		return OpenAIWSIngressModeOff
	case OpenAIWSIngressModeCtxPool:
		return OpenAIWSIngressModeCtxPool
	case OpenAIWSIngressModePassthrough:
		return OpenAIWSIngressModePassthrough
	case OpenAIWSIngressModeHTTPBridge:
		return OpenAIWSIngressModeHTTPBridge
	case OpenAIWSIngressModeShared:
		return OpenAIWSIngressModeShared
	case OpenAIWSIngressModeDedicated:
		return OpenAIWSIngressModeDedicated
	default:
		return ""
	}
}

func NormalizeOpenAIWSIngressDefaultMode(mode string) string {
	if normalized := normalizeOpenAIWSIngressMode(mode); normalized != "" {
		if normalized == OpenAIWSIngressModeShared || normalized == OpenAIWSIngressModeDedicated {
			return OpenAIWSIngressModeCtxPool
		}
		return normalized
	}
	return OpenAIWSIngressModeCtxPool
}

// ResolveOpenAIResponsesWebSocketV2Mode 返回账号在 WSv2 ingress 下的有效模式（off/ctx_pool/passthrough）。
//
// 优先级：
// 1. 分类型 mode 新字段（string）
// 2. 分类型 enabled 旧字段（bool）
// 3. 兼容 enabled 旧字段（bool）
// 4. defaultMode（非法时回退 ctx_pool）
func (a *Account) ResolveOpenAIResponsesWebSocketV2Mode(defaultMode string) string {
	resolvedDefault := NormalizeOpenAIWSIngressDefaultMode(defaultMode)
	if a == nil || !a.IsOpenAI() {
		return OpenAIWSIngressModeOff
	}
	if a.Extra == nil {
		return resolvedDefault
	}

	resolveModeString := func(key string) (string, bool) {
		raw, ok := a.Extra[key]
		if !ok {
			return "", false
		}
		mode, ok := raw.(string)
		if !ok {
			return "", false
		}
		normalized := normalizeOpenAIWSIngressMode(mode)
		if normalized == "" {
			return "", false
		}
		return normalized, true
	}
	resolveBoolMode := func(key string) (string, bool) {
		raw, ok := a.Extra[key]
		if !ok {
			return "", false
		}
		enabled, ok := raw.(bool)
		if !ok {
			return "", false
		}
		if enabled {
			return OpenAIWSIngressModeCtxPool, true
		}
		return OpenAIWSIngressModeOff, true
	}

	if a.IsOpenAIOAuth() {
		if mode, ok := resolveModeString("openai_oauth_responses_websockets_v2_mode"); ok {
			return mode
		}
		if mode, ok := resolveBoolMode("openai_oauth_responses_websockets_v2_enabled"); ok {
			return mode
		}
	}
	if a.IsOpenAIApiKey() {
		if mode, ok := resolveModeString("openai_apikey_responses_websockets_v2_mode"); ok {
			return mode
		}
		if mode, ok := resolveBoolMode("openai_apikey_responses_websockets_v2_enabled"); ok {
			return mode
		}
	}
	if mode, ok := resolveBoolMode("responses_websockets_v2_enabled"); ok {
		return mode
	}
	if mode, ok := resolveBoolMode("openai_ws_enabled"); ok {
		return mode
	}
	// 兼容旧值：shared/dedicated 语义都归并到 ctx_pool。
	if resolvedDefault == OpenAIWSIngressModeShared || resolvedDefault == OpenAIWSIngressModeDedicated {
		return OpenAIWSIngressModeCtxPool
	}
	return resolvedDefault
}

// IsOpenAIWSForceHTTPEnabled 返回账号级"强制 HTTP"开关。
// 字段：accounts.extra.openai_ws_force_http。
func (a *Account) IsOpenAIWSForceHTTPEnabled() bool {
	if a == nil || !a.IsOpenAI() || a.Extra == nil {
		return false
	}
	enabled, ok := a.Extra["openai_ws_force_http"].(bool)
	return ok && enabled
}

// IsOpenAIResponsesFlattenNamespacesEnabled returns the account-level
// compatibility switch for upstreams that do not understand Codex namespace
// tools. The native OpenAI OAuth endpoint supports namespaces, so the default
// is to preserve them.
func (a *Account) IsOpenAIResponsesFlattenNamespacesEnabled() bool {
	if a == nil || !a.IsOpenAI() || a.Extra == nil {
		return false
	}
	enabled, ok := a.Extra["openai_responses_flatten_namespaces"].(bool)
	return ok && enabled
}

// IsOpenAIWSAllowStoreRecoveryEnabled 返回账号级 store 恢复开关。
// 字段：accounts.extra.openai_ws_allow_store_recovery。
func (a *Account) IsOpenAIWSAllowStoreRecoveryEnabled() bool {
	if a == nil || !a.IsOpenAI() || a.Extra == nil {
		return false
	}
	enabled, ok := a.Extra["openai_ws_allow_store_recovery"].(bool)
	return ok && enabled
}

// IsOpenAIOAuthPassthroughEnabled 兼容旧接口，等价于 OAuth 账号的 IsOpenAIPassthroughEnabled。
func (a *Account) IsOpenAIOAuthPassthroughEnabled() bool {
	return a != nil && a.IsOpenAIOAuth() && a.IsOpenAIPassthroughEnabled()
}

// IsCodexCLIOnlyEnabled 返回 OpenAI OAuth 账号是否启用"仅允许 Codex 官方客户端"。
// 字段：accounts.extra.codex_cli_only。
// 字段缺失或类型不正确时，按 false（关闭）处理。
func (a *Account) IsCodexCLIOnlyEnabled() bool {
	if a == nil || !a.IsOpenAIOAuth() || a.Extra == nil {
		return false
	}
	enabled, ok := a.Extra["codex_cli_only"].(bool)
	return ok && enabled
}

// IsCodexCLIOnlyAppServerAllowed 返回 codex_cli_only 账号是否额外放行 Codex app-server
// 第三方客户端（运行时与全局 app_server 开关 OR）。字段：accounts.extra.codex_cli_only_allow_app_server。
// 仅在 codex_cli_only 已启用时有意义；字段缺失或类型不符按 false（不放行）处理。
func (a *Account) IsCodexCLIOnlyAppServerAllowed() bool {
	if !a.IsCodexCLIOnlyEnabled() {
		return false
	}
	v, ok := a.Extra["codex_cli_only_allow_app_server"].(bool)
	return ok && v
}
