package service

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
)

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

type SystemSettings struct {
	RegistrationEnabled              bool
	EmailVerifyEnabled               bool
	RegistrationEmailSuffixWhitelist []string
	PromoCodeEnabled                 bool
	PasswordResetEnabled             bool
	FrontendURL                      string
	InvitationCodeEnabled            bool
	TotpEnabled                      bool // TOTP 双因素认证
	PasskeyEnabled                   bool // Passkey 登录
	SessionBindingEnabled            bool // 会话 IP/UA 绑定（变更即失效）
	StepUpEnabled                    bool // 敏感操作 step-up 2FA 门控
	AuditLogRetentionDays            int  // 审计日志保留天数（<=0 永久保留）
	LoginAgreementEnabled            bool
	LoginAgreementMode               string
	LoginAgreementUpdatedAt          string
	LoginAgreementDocuments          []LoginAgreementDocument

	SMTPHost               string
	SMTPPort               int
	SMTPUsername           string
	SMTPPassword           string
	SMTPPasswordConfigured bool
	SMTPFrom               string
	SMTPFromName           string
	SMTPUseTLS             bool

	TurnstileEnabled                       bool
	TurnstileSiteKey                       string
	TurnstileSecretKey                     string
	TurnstileSecretKeyConfigured           bool
	RecaptchaEnabled                       bool
	RecaptchaSiteKey                       string
	RecaptchaSecretKey                     string
	RecaptchaSecretKeyConfigured           bool
	CapEnabled                             bool
	CapAPIEndpoint                         string
	CapSecretKey                           string
	CapSecretKeyConfigured                 bool
	TencentCaptchaEnabled                  bool
	TencentCaptchaAppID                    string
	TencentCaptchaAppSecretKey             string
	TencentCaptchaAppSecretKeyConfigured   bool
	TencentCaptchaCloudSecretID            string
	TencentCaptchaCloudSecretIDConfigured  bool
	TencentCaptchaCloudSecretKey           string
	TencentCaptchaCloudSecretKeyConfigured bool
	TencentCaptchaRegion                   string
	AliyunCaptchaEnabled                   bool
	AliyunCaptchaAccessKeyID               string
	AliyunCaptchaAccessKeyIDConfigured     bool
	AliyunCaptchaAccessKeySecret           string
	AliyunCaptchaAccessKeySecretConfigured bool
	AliyunCaptchaSceneID                   string
	AliyunCaptchaPrefix                    string
	AliyunCaptchaRegion                    string
	LocalCaptchaEnabled                    bool
	APIKeyACLTrustForwardedIP              bool
	ClientIPResolutionMode                 string
	ClientIPTrustedProxies                 []string
	ClientIPResolutionStatus               ip.ResolutionStatus

	// LinuxDo Connect OAuth 登录
	LinuxDoConnectEnabled                bool
	LinuxDoConnectClientID               string
	LinuxDoConnectClientSecret           string
	LinuxDoConnectClientSecretConfigured bool
	LinuxDoConnectRedirectURL            string

	// DingTalk Connect OAuth 登录
	DingTalkConnectEnabled                 bool
	DingTalkConnectClientID                string
	DingTalkConnectClientSecret            string
	DingTalkConnectClientSecretConfigured  bool
	DingTalkConnectRedirectURL             string
	DingTalkConnectCorpRestrictionPolicy   string
	DingTalkConnectInternalCorpID          string
	DingTalkConnectBypassRegistration      bool
	DingTalkConnectSyncCorpEmail           bool
	DingTalkConnectSyncDisplayName         bool
	DingTalkConnectSyncDept                bool
	DingTalkConnectSyncCorpEmailAttrKey    string
	DingTalkConnectSyncDisplayNameAttrKey  string
	DingTalkConnectSyncDeptAttrKey         string
	DingTalkConnectSyncCorpEmailAttrName   string
	DingTalkConnectSyncDisplayNameAttrName string
	DingTalkConnectSyncDeptAttrName        string

	// WeChat Connect OAuth 登录
	WeChatConnectEnabled                   bool
	WeChatConnectAppID                     string
	WeChatConnectAppSecret                 string
	WeChatConnectAppSecretConfigured       bool
	WeChatConnectOpenAppID                 string
	WeChatConnectOpenAppSecret             string
	WeChatConnectOpenAppSecretConfigured   bool
	WeChatConnectMPAppID                   string
	WeChatConnectMPAppSecret               string
	WeChatConnectMPAppSecretConfigured     bool
	WeChatConnectMobileAppID               string
	WeChatConnectMobileAppSecret           string
	WeChatConnectMobileAppSecretConfigured bool
	WeChatConnectOpenEnabled               bool
	WeChatConnectMPEnabled                 bool
	WeChatConnectMobileEnabled             bool
	WeChatConnectMode                      string
	WeChatConnectScopes                    string
	WeChatConnectRedirectURL               string
	WeChatConnectFrontendRedirectURL       string

	// Generic OIDC OAuth 登录
	OIDCConnectEnabled                bool
	OIDCConnectProviderName           string
	OIDCConnectClientID               string
	OIDCConnectClientSecret           string
	OIDCConnectClientSecretConfigured bool
	OIDCConnectIssuerURL              string
	OIDCConnectDiscoveryURL           string
	OIDCConnectAuthorizeURL           string
	OIDCConnectTokenURL               string
	OIDCConnectUserInfoURL            string
	OIDCConnectJWKSURL                string
	OIDCConnectScopes                 string
	OIDCConnectRedirectURL            string
	OIDCConnectFrontendRedirectURL    string
	OIDCConnectTokenAuthMethod        string
	OIDCConnectUsePKCE                bool
	OIDCConnectValidateIDToken        bool
	OIDCConnectAllowedSigningAlgs     string
	OIDCConnectClockSkewSeconds       int
	OIDCConnectRequireEmailVerified   bool
	OIDCConnectUserInfoEmailPath      string
	OIDCConnectUserInfoIDPath         string
	OIDCConnectUserInfoUsernamePath   string

	// GitHub / Google 邮箱快捷登录
	GitHubOAuthEnabled                bool
	GitHubOAuthClientID               string
	GitHubOAuthClientSecret           string
	GitHubOAuthClientSecretConfigured bool
	GitHubOAuthRedirectURL            string
	GitHubOAuthFrontendRedirectURL    string
	GoogleOAuthEnabled                bool
	GoogleOAuthClientID               string
	GoogleOAuthClientSecret           string
	GoogleOAuthClientSecretConfigured bool
	GoogleOAuthRedirectURL            string
	GoogleOAuthFrontendRedirectURL    string

	SiteName                    string
	SiteLogo                    string
	SiteSubtitle                string
	APIBaseURL                  string
	ContactInfo                 string
	DocURL                      string
	HomeContent                 string
	CompactHomeEnabled          bool
	HideCcsImportButton         bool
	PurchaseSubscriptionEnabled bool
	PurchaseSubscriptionURL     string
	TableDefaultPageSize        int
	TablePageSizeOptions        []int
	CustomMenuItems             string // JSON array of custom menu items
	CustomEndpoints             string // JSON array of custom endpoints

	DefaultConcurrency           int
	DefaultBalance               float64
	RiskControlEnabled           bool
	CyberSessionBlockEnabled     bool
	CyberSessionBlockTTLSeconds  int
	CyberPolicyUserAllowlist     string
	AffiliateEnabled             bool
	AffiliateRebateRate          float64
	AffiliateRebateFreezeHours   int
	AffiliateRebateDurationDays  int
	AffiliateRebatePerInviteeCap float64
	AdminRechargeRebateEnabled   bool
	DefaultUserRPMLimit          int
	DefaultSubscriptions         []DefaultSubscriptionSetting

	// Model fallback configuration
	EnableModelFallback      bool   `json:"enable_model_fallback"`
	FallbackModelAnthropic   string `json:"fallback_model_anthropic"`
	FallbackModelOpenAI      string `json:"fallback_model_openai"`
	FallbackModelGemini      string `json:"fallback_model_gemini"`
	FallbackModelAntigravity string `json:"fallback_model_antigravity"`

	// Identity patch configuration (Claude -> Gemini)
	EnableIdentityPatch bool   `json:"enable_identity_patch"`
	IdentityPatchPrompt string `json:"identity_patch_prompt"`

	// Ops monitoring (vNext)
	OpsMonitoringEnabled         bool
	OpsRealtimeMonitoringEnabled bool
	OpsQueryModeDefault          string
	OpsMetricsIntervalSeconds    int

	// Channel Monitor feature
	ChannelMonitorEnabled                bool   `json:"channel_monitor_enabled"`
	ChannelMonitorDefaultIntervalSeconds int    `json:"channel_monitor_default_interval_seconds"`
	ChannelMonitorTimelinePoints         int    `json:"channel_monitor_timeline_points"`
	ChannelMonitorLatencyUnit            string `json:"channel_monitor_latency_unit"`
	ChannelMonitorPublicShareEnabled     bool   `json:"channel_monitor_public_share_enabled"`
	ChannelMonitorPublicShareRequireAuth bool   `json:"channel_monitor_public_share_require_auth"`
	ChannelMonitorUserGroupScope         bool   `json:"channel_monitor_user_group_scope"`
	ChannelMonitorPassiveMinSamples      int    `json:"channel_monitor_passive_min_samples"`
	ChannelMonitorUserRankingEnabled     bool   `json:"channel_monitor_user_ranking_enabled"`

	// Available Channels feature (user-facing aggregate view)
	AvailableChannelsEnabled bool `json:"available_channels_enabled"`

	// Support Chat feature
	SupportChatEnabled          bool `json:"support_chat_enabled"`
	SupportChatRetentionEnabled bool `json:"support_chat_retention_enabled"`
	SupportChatRetentionDays    int  `json:"support_chat_retention_days"`

	// Model Plaza feature (public group/model pricing showcase)
	ModelPlazaEnabled          bool   `json:"model_plaza_enabled"`
	ModelPlazaRequireAuth      bool   `json:"model_plaza_require_auth"`
	ModelPlazaAutoPublicModels bool   `json:"model_plaza_auto_public_models"`
	ModelPlazaDescription      string `json:"model_plaza_description"`

	// Media Studio image, video, and batch generation workspace.
	MediaStudioEnabled bool `json:"media_studio_enabled"`

	// Activity Center campaign workspace.
	ActivityCenterEnabled bool `json:"activity_center_enabled"`

	// Subscription plans feature toggle (default true; opt-out).
	SubscriptionsEnabled bool `json:"subscriptions_enabled"`

	// Custom model configuration feature toggle
	CustomModelConfigEnabled bool `json:"custom_model_config_enabled"`

	// Administrator account-scoped IPv6 egress management surface.
	IPv6EgressUIEnabled bool `json:"ipv6_egress_ui_enabled"`

	// Claude Code version check
	MinClaudeCodeVersion string
	MaxClaudeCodeVersion string

	// 分组隔离：允许未分组 Key 调度（默认 false → 403）
	AllowUngroupedKeyScheduling            bool
	SchedulerV2Enabled                     bool
	SchedulerV2Status                      string
	SchedulerV2Error                       string
	SchedulerV2CandidateLimit              int
	SchedulerV2ScanLimit                   int
	RequestPriorityAdmissionEnabled        bool
	RequestPriorityPendingLimitPerInstance int
	RequestPriorityPendingMiBPerInstance   int

	// Backend 模式：禁用用户注册和自助服务，仅管理员可登录
	BackendModeEnabled bool

	// 流模式性能优化：按完整 SSE 事件合并下游 flush，默认关闭
	StreamModePerformanceEnabled bool
	// OpenAI WS mode 路由：数据库未配置时沿用 gateway.openai_ws.mode_router_v2_enabled。
	OpenAIWSModeRouterV2Enabled bool
	// OpenAI TTFT 使用首个客户端可见输出口径；默认开启，关闭后使用 0.1.179 口径。
	OpenAIVisibleOutputTTFTEnabled bool

	// Gateway forwarding behavior
	OpenAIRequestTimezoneEnabled           bool
	ImageIndependentSchedulingEnabled      bool
	OpenAIImagesLegacyEnabled              bool
	OpenAIRequestTimezone                  string
	OpenAILocationEnabled                  bool
	OpenAILocationLatitude                 float64
	OpenAILocationLongitude                float64
	OpenAIOAuthForceRelayEnabled           bool   `json:"openai_oauth_force_relay_enabled"`
	OpenAIOAuthForceRelayBaseURL           string `json:"openai_oauth_force_relay_base_url"`
	OpenAIOAuthAttestationEnabled          bool   `json:"openai_oauth_attestation_enabled"`
	OpenAILenovoAttributionEnabled         bool   `json:"openai_lenovo_attribution_enabled"`
	EnableFingerprintUnification           bool   // 是否统一 OAuth 账号的指纹头（默认 true）
	EnableMetadataPassthrough              bool   // 是否透传客户端原始 metadata（默认 false）
	EnableCCHSigning                       bool   // 已废弃 no-op：新版 CLI 取消 cch 签名后网关不再注入/签名 cch，开关无效果
	EnableClaudeOAuthSystemPromptInjection bool   // 是否对 Claude OAuth mimic 路径注入 Claude Code system blocks（默认 true）
	ClaudeOAuthSystemPrompt                string // Claude OAuth mimic 路径注入的通用扩展 system prompt；空值使用内置默认
	ClaudeOAuthSystemPromptBlocks          string // Claude OAuth mimic 路径注入的 system blocks JSON 配置；空值使用内置默认
	EnableAnthropicCacheTTL1hInjection     bool   // 是否对 Anthropic OAuth/SetupToken 请求体注入 1h cache_control ttl（默认 false）
	EnableClientDatelineNormalization      bool   // 是否对 Anthropic OAuth/SetupToken 请求体做客户端 dateline 归一化（默认 true）
	RewriteMessageCacheControl             bool   // 是否改写 messages[*].content[*].cache_control（默认 false）
	AntigravityUserAgentVersion            string // Antigravity 上游 User-Agent 版本号；空值使用配置/默认值
	OpenAICodexUserAgent                   string // OpenAI Codex 上游完整 User-Agent；空值按生效版本生成标准 CLI UA
	OpenAICodexClientVersion               string // 管理员固定的 Codex 客户端版本；空值跟随同步值
	OpenAICodexClientVersionSynced         string // 自动同步到的官方最新稳定版，只读展示
	OpenAICodexVersionAutoSyncEnabled      bool   // 是否自动同步 Codex 客户端版本，默认 true
	MinCodexVersion                        string // codex_cli_only 最低 Codex 引擎版本；空=不检查
	MaxCodexVersion                        string // codex_cli_only 最高 Codex 引擎版本；空=不检查
	CodexCLIOnlyBlacklist                  string // codex_cli_only 全局黑名单 JSON（[]AllowedClientEntry，OR deny）
	CodexCLIOnlyWhitelist                  string // codex_cli_only 全局白名单 JSON（[]AllowedClientEntry，AND allow）
	CodexCLIOnlyAllowAppServerClients      bool   // codex_cli_only App Server 开关：对未列名客户端开闸（默认 false）
	CodexCLIOnlyEngineFingerprintSignals   string // codex_cli_only 引擎指纹门信号列表 JSON（[]EngineFingerprintSignal）

	// Web Search Emulation
	WebSearchEmulationEnabled bool // 是否启用 web search 模拟

	// Payment visible method routing
	PaymentVisibleMethodAlipaySource string
	PaymentVisibleMethodWxpaySource  string
	// Legacy response fields only; updates do not persist these flags.
	PaymentVisibleMethodAlipayEnabled bool
	PaymentVisibleMethodWxpayEnabled  bool

	// OpenAI 账号调度
	OpenAILowUpstreamRatePriorityEnabled                   bool
	OpenAIOAuthSchedulingRateMultiplier                    float64
	OpenAIOAuthSchedulingUseAccountRate                    bool
	OpenAISchedulingAccountRateFallbackEnabled             bool
	OpenAIContentSessionBurstBalanceEnabled                bool
	OpenAISessionIDRateLimitEnabled                        bool
	OpenAISessionIDRateLimitPerMinute                      int
	OpenAIOAuthGatewayRateLimitEnabled                     bool
	OpenAIOAuthGatewayRateLimitRPM                         int
	OpenAIOAuthGatewayRateLimitBurst                       int
	OpenAIRequestIntegrityObserveEnabled                   bool
	OpenAIAdvancedSchedulerEnabled                         bool
	OpenAIAdvancedSchedulerStickyWeightedEnabled           bool
	OpenAIAdvancedSchedulerSubscriptionPriorityEnabled     bool
	OpenAIAdvancedSchedulerLBTopK                          string
	OpenAIAdvancedSchedulerWeightPriority                  string
	OpenAIAdvancedSchedulerWeightLoad                      string
	OpenAIAdvancedSchedulerWeightQueue                     string
	OpenAIAdvancedSchedulerWeightErrorRate                 string
	OpenAIAdvancedSchedulerWeightTTFT                      string
	OpenAIAdvancedSchedulerWeightReset                     string
	OpenAIAdvancedSchedulerWeightQuotaHeadroom             string
	OpenAIAdvancedSchedulerWeightUpstreamCost              string
	OpenAIAdvancedSchedulerWeightPreviousResponse          string
	OpenAIAdvancedSchedulerWeightSessionSticky             string
	OpenAIAdvancedSchedulerEffectiveLBTopK                 string
	OpenAIAdvancedSchedulerEffectiveWeightPriority         string
	OpenAIAdvancedSchedulerEffectiveWeightLoad             string
	OpenAIAdvancedSchedulerEffectiveWeightQueue            string
	OpenAIAdvancedSchedulerEffectiveWeightErrorRate        string
	OpenAIAdvancedSchedulerEffectiveWeightTTFT             string
	OpenAIAdvancedSchedulerEffectiveWeightReset            string
	OpenAIAdvancedSchedulerEffectiveWeightQuotaHeadroom    string
	OpenAIAdvancedSchedulerEffectiveWeightUpstreamCost     string
	OpenAIAdvancedSchedulerEffectiveWeightPreviousResponse string
	OpenAIAdvancedSchedulerEffectiveWeightSessionSticky    string

	// 余额不足提醒
	BalanceLowNotifyEnabled     bool
	BalanceLowNotifyThreshold   float64
	BalanceLowNotifyRechargeURL string

	// 订阅到期提醒
	SubscriptionExpiryNotifyEnabled bool

	// 账号限额通知
	AccountQuotaNotifyEnabled bool
	AccountQuotaNotifyEmails  []NotifyEmailEntry

	// 系统全局默认平台配额（key = platform，nil/缺省 = 不限制）
	DefaultPlatformQuotas map[string]*DefaultPlatformQuotaSetting `json:"default_platform_quotas"`
	// 管理员创建的普通用户是否也套用全局默认平台配额（默认 false，仅注册时分配）
	DefaultPlatformQuotasApplyToAdminCreated bool

	// 允许终端用户在用量页查看自己的失败请求
	AllowUserViewErrorRequests bool
	// 允许终端用户查看自己的用量记录详情与计费过程
	AllowUserViewUsageDetails bool

	// 中国模型内置价按官网人民币价计费（默认 true）
	CNModelCNYPricingEnabled bool
}

type DefaultSubscriptionSetting struct {
	GroupID      int64 `json:"group_id"`
	ValidityDays int   `json:"validity_days"`
}

type PublicSettings struct {
	RegistrationEnabled              bool
	EmailVerifyEnabled               bool
	ForceEmailOnThirdPartySignup     bool
	RegistrationEmailSuffixWhitelist []string
	PromoCodeEnabled                 bool
	PasswordResetEnabled             bool
	InvitationCodeEnabled            bool
	TotpEnabled                      bool // TOTP 双因素认证
	PasskeyEnabled                   bool
	LoginAgreementEnabled            bool
	LoginAgreementMode               string
	LoginAgreementUpdatedAt          string
	LoginAgreementRevision           string
	LoginAgreementDocuments          []LoginAgreementDocument
	TurnstileEnabled                 bool
	TurnstileSiteKey                 string
	RecaptchaEnabled                 bool
	RecaptchaSiteKey                 string
	CapEnabled                       bool
	CapAPIEndpoint                   string
	TencentCaptchaEnabled            bool
	TencentCaptchaAppID              string
	TencentCaptchaRegion             string
	AliyunCaptchaEnabled             bool
	AliyunCaptchaSceneID             string
	AliyunCaptchaPrefix              string
	AliyunCaptchaRegion              string
	LocalCaptchaEnabled              bool
	SiteName                         string
	SiteLogo                         string
	SiteSubtitle                     string
	APIBaseURL                       string
	ContactInfo                      string
	DocURL                           string
	HomeContent                      string
	CompactHomeEnabled               bool
	HideCcsImportButton              bool

	PurchaseSubscriptionEnabled bool
	PurchaseSubscriptionURL     string
	TableDefaultPageSize        int
	TablePageSizeOptions        []int
	CustomMenuItems             string // JSON array of custom menu items
	CustomEndpoints             string // JSON array of custom endpoints

	LinuxDoOAuthEnabled      bool
	DingTalkOAuthEnabled     bool
	WeChatOAuthEnabled       bool
	WeChatOAuthOpenEnabled   bool
	WeChatOAuthMPEnabled     bool
	WeChatOAuthMobileEnabled bool
	MCPEnabled               bool
	BackendModeEnabled       bool
	PaymentEnabled           bool
	OIDCOAuthEnabled         bool
	OIDCOAuthProviderName    string
	GitHubOAuthEnabled       bool
	GoogleOAuthEnabled       bool
	Version                  string

	BalanceLowNotifyEnabled     bool
	AccountQuotaNotifyEnabled   bool
	BalanceLowNotifyThreshold   float64
	BalanceLowNotifyRechargeURL string

	// Channel Monitor feature
	ChannelMonitorEnabled                bool   `json:"channel_monitor_enabled"`
	ChannelMonitorDefaultIntervalSeconds int    `json:"channel_monitor_default_interval_seconds"`
	ChannelMonitorTimelinePoints         int    `json:"channel_monitor_timeline_points"`
	ChannelMonitorLatencyUnit            string `json:"channel_monitor_latency_unit"`
	ChannelMonitorPublicShareEnabled     bool   `json:"channel_monitor_public_share_enabled"`
	ChannelMonitorPublicShareRequireAuth bool   `json:"channel_monitor_public_share_require_auth"`

	// Available Channels feature (user-facing aggregate view)
	AvailableChannelsEnabled bool `json:"available_channels_enabled"`

	// Support Chat feature
	SupportChatEnabled bool `json:"support_chat_enabled"`

	// Model Plaza feature (public group/model pricing showcase)
	ModelPlazaEnabled     bool `json:"model_plaza_enabled"`
	ModelPlazaRequireAuth bool `json:"model_plaza_require_auth"`

	// Media Studio image, video, and batch generation workspace.
	MediaStudioEnabled bool `json:"media_studio_enabled"`

	// Activity Center campaign workspace.
	ActivityCenterEnabled bool `json:"activity_center_enabled"`

	// Subscription plans feature toggle (default true; opt-out).
	SubscriptionsEnabled bool `json:"subscriptions_enabled"`

	// Custom model configuration feature toggle
	CustomModelConfigEnabled bool `json:"custom_model_config_enabled"`

	// Administrator account-scoped IPv6 egress management surface.
	IPv6EgressUIEnabled bool `json:"ipv6_egress_ui_enabled"`

	// Affiliate (邀请返利) feature toggle
	AffiliateEnabled bool `json:"affiliate_enabled"`

	// 风控中心功能开关
	RiskControlEnabled bool `json:"risk_control_enabled"`

	// 允许终端用户在用量页查看自己的失败请求
	AllowUserViewErrorRequests bool `json:"allow_user_view_error_requests"`
	// 允许终端用户查看自己的用量记录详情与计费过程
	AllowUserViewUsageDetails bool `json:"allow_user_view_usage_details"`
}

type LoginAgreementDocument struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	ContentMD string `json:"content_md"`
}

type WeChatConnectOAuthConfig struct {
	Enabled             bool
	LegacyAppID         string
	LegacyAppSecret     string
	OpenAppID           string
	OpenAppSecret       string
	MPAppID             string
	MPAppSecret         string
	MobileAppID         string
	MobileAppSecret     string
	OpenEnabled         bool
	MPEnabled           bool
	MobileEnabled       bool
	Mode                string
	Scopes              string
	RedirectURL         string
	FrontendRedirectURL string
}

func (cfg WeChatConnectOAuthConfig) SupportsMode(mode string) bool {
	switch normalizeWeChatConnectModeSetting(mode) {
	case "mp":
		return cfg.MPEnabled
	case "mobile":
		return cfg.MobileEnabled
	default:
		return cfg.OpenEnabled
	}
}

func (cfg WeChatConnectOAuthConfig) ScopeForMode(mode string) string {
	switch normalizeWeChatConnectModeSetting(mode) {
	case "mp":
		return normalizeWeChatConnectScopeSetting(cfg.Scopes, "mp")
	case "mobile":
		return ""
	}
	return defaultWeChatConnectScopeForMode("open")
}

func (cfg WeChatConnectOAuthConfig) AppIDForMode(mode string) string {
	switch normalizeWeChatConnectModeSetting(mode) {
	case "mp":
		return strings.TrimSpace(firstNonEmpty(cfg.MPAppID, cfg.LegacyAppID))
	case "mobile":
		return strings.TrimSpace(firstNonEmpty(cfg.MobileAppID, cfg.LegacyAppID))
	}
	return strings.TrimSpace(firstNonEmpty(cfg.OpenAppID, cfg.LegacyAppID))
}

func (cfg WeChatConnectOAuthConfig) AppSecretForMode(mode string) string {
	switch normalizeWeChatConnectModeSetting(mode) {
	case "mp":
		return strings.TrimSpace(firstNonEmpty(cfg.MPAppSecret, cfg.LegacyAppSecret))
	case "mobile":
		return strings.TrimSpace(firstNonEmpty(cfg.MobileAppSecret, cfg.LegacyAppSecret))
	}
	return strings.TrimSpace(firstNonEmpty(cfg.OpenAppSecret, cfg.LegacyAppSecret))
}

// StreamTimeoutSettings 流请求响应头超时及超时后的账户处理配置。
type StreamTimeoutSettings struct {
	// ResponseHeaderTimeoutDegradationEnabled 是否启用 LLM 流响应头超时降级。
	ResponseHeaderTimeoutDegradationEnabled bool `json:"response_header_timeout_degradation_enabled"`
	// ResponseHeaderTimeoutSeconds 流请求等待上游响应头的时间（秒）。
	ResponseHeaderTimeoutSeconds int `json:"response_header_timeout_seconds"`
	// Enabled 是否启用流超时处理
	Enabled bool `json:"enabled"`
	// Action 超时后的处理方式: "temp_unsched" | "error" | "none"
	Action string `json:"action"`
	// TempUnschedMinutes 临时不可调度持续时间（分钟）
	TempUnschedMinutes int `json:"temp_unsched_minutes"`
	// ThresholdCount 触发阈值次数（累计多少次超时才触发）
	ThresholdCount int `json:"threshold_count"`
	// ThresholdWindowMinutes 阈值窗口时间（分钟）
	ThresholdWindowMinutes int `json:"threshold_window_minutes"`
	// OpenAIFirstOutputTimeoutSeconds OpenAI Responses 首个语义输出截止时间（秒），0 表示关闭。
	OpenAIFirstOutputTimeoutSeconds int `json:"openai_first_output_timeout_seconds"`
	// OpenAIHighEffortFirstOutputTimeoutSeconds high/xhigh/max 推理的首个语义输出截止时间（秒），0 表示沿用标准值。
	OpenAIHighEffortFirstOutputTimeoutSeconds int `json:"openai_high_effort_first_output_timeout_seconds"`
	// StreamKeepaliveIntervalSeconds 下游 SSE 注释心跳间隔（秒），0 表示关闭。
	StreamKeepaliveIntervalSeconds int `json:"stream_keepalive_interval_seconds"`
}

const (
	DefaultStreamResponseHeaderTimeoutSeconds = 20
	MinStreamResponseHeaderTimeoutSeconds     = 1
	MaxStreamResponseHeaderTimeoutSeconds     = 300
	DefaultOpenAIFirstOutputTimeoutSeconds    = 90
	MinOpenAIFirstOutputTimeoutSeconds        = 30
	MaxOpenAIFirstOutputTimeoutSeconds        = 600
	DefaultOpenAIHighEffortFirstOutputSeconds = 180
	MaxOpenAIHighEffortFirstOutputSeconds     = 1800
	DefaultStreamKeepaliveIntervalSeconds     = 10
	MinStreamKeepaliveIntervalSeconds         = 5
	MaxStreamKeepaliveIntervalSeconds         = 30
)

// OpenAIStreamRuntimeSettings is the request-hot-path snapshot of the
// administrator-controlled OpenAI stream startup policy.
type OpenAIStreamRuntimeSettings struct {
	FirstOutputTimeoutSeconds    int
	HighEffortFirstOutputSeconds int
	KeepaliveIntervalSeconds     int
}

// StreamTimeoutAction 流超时处理方式常量
const (
	StreamTimeoutActionTempUnsched = "temp_unsched" // 临时不可调度
	StreamTimeoutActionError       = "error"        // 标记为错误状态
	StreamTimeoutActionNone        = "none"         // 不处理
)

// DefaultStreamTimeoutSettings 返回默认的流超时配置
func DefaultStreamTimeoutSettings() *StreamTimeoutSettings {
	return &StreamTimeoutSettings{
		ResponseHeaderTimeoutDegradationEnabled:   true,
		ResponseHeaderTimeoutSeconds:              DefaultStreamResponseHeaderTimeoutSeconds,
		Enabled:                                   false,
		Action:                                    StreamTimeoutActionTempUnsched,
		TempUnschedMinutes:                        5,
		ThresholdCount:                            3,
		ThresholdWindowMinutes:                    10,
		OpenAIFirstOutputTimeoutSeconds:           DefaultOpenAIFirstOutputTimeoutSeconds,
		OpenAIHighEffortFirstOutputTimeoutSeconds: DefaultOpenAIHighEffortFirstOutputSeconds,
		StreamKeepaliveIntervalSeconds:            DefaultStreamKeepaliveIntervalSeconds,
	}
}

// RectifierSettings 请求整流器配置
type RectifierSettings struct {
	Enabled                  bool     `json:"enabled"`                    // 总开关
	ThinkingSignatureEnabled bool     `json:"thinking_signature_enabled"` // Thinking 签名整流
	ThinkingBudgetEnabled    bool     `json:"thinking_budget_enabled"`    // Thinking Budget 整流
	ThinkingDisplayMode      string   `json:"thinking_display_mode"`      // 思考摘要注入：off | display_only | force
	APIKeySignatureEnabled   bool     `json:"apikey_signature_enabled"`   // API Key 签名整流开关
	APIKeySignaturePatterns  []string `json:"apikey_signature_patterns"`  // API Key 自定义匹配关键词
}

// DefaultRectifierSettings 返回默认的整流器配置（全部启用）
//
// ThinkingDisplayMode 默认取 display_only 而非 force：display_only 只是把已经发生、
// 已经计费的思考摘要取消隐藏，零成本零风险；force 会为未开启思考的请求真正开启思考，
// 属于成本与缓存行为的改变，应由运维显式选择。
func DefaultRectifierSettings() *RectifierSettings {
	return &RectifierSettings{
		Enabled:                  true,
		ThinkingSignatureEnabled: true,
		ThinkingBudgetEnabled:    true,
		ThinkingDisplayMode:      ThinkingDisplayModeDisplayOnly,
	}
}

// Beta Policy 策略常量
const (
	BetaPolicyActionPass   = "pass"   // 透传，不做任何处理
	BetaPolicyActionFilter = "filter" // 过滤，从 beta header 中移除该 token
	BetaPolicyActionBlock  = "block"  // 拦截，直接返回错误

	BetaPolicyScopeAll     = "all"     // 所有账号类型
	BetaPolicyScopeOAuth   = "oauth"   // 仅 OAuth 账号
	BetaPolicyScopeAPIKey  = "apikey"  // 仅 API Key 账号
	BetaPolicyScopeBedrock = "bedrock" // 仅 AWS Bedrock 账号
)

// BetaPolicyRule 单条 Beta 策略规则
type BetaPolicyRule struct {
	BetaToken            string   `json:"beta_token"`                       // beta token 值
	Action               string   `json:"action"`                           // "pass" | "filter" | "block"
	Scope                string   `json:"scope"`                            // "all" | "oauth" | "apikey" | "bedrock"
	ErrorMessage         string   `json:"error_message,omitempty"`          // 自定义错误消息 (action=block 时生效)
	ModelWhitelist       []string `json:"model_whitelist,omitempty"`        // 模型匹配模式列表（为空=对所有模型生效）
	FallbackAction       string   `json:"fallback_action,omitempty"`        // 未匹配白名单的模型的处理方式
	FallbackErrorMessage string   `json:"fallback_error_message,omitempty"` // 未匹配白名单时的自定义错误消息 (fallback_action=block 时生效)
}

// BetaPolicySettings Beta 策略配置
type BetaPolicySettings struct {
	Rules []BetaPolicyRule `json:"rules"`
}

// OverloadCooldownSettings 529过载冷却配置
type OverloadCooldownSettings struct {
	// Enabled 是否在收到529时暂停账号调度
	Enabled bool `json:"enabled"`
	// CooldownMinutes 冷却时长（分钟）
	CooldownMinutes int `json:"cooldown_minutes"`
}

// RateLimit429CooldownSettings 429默认回避配置
type RateLimit429CooldownSettings struct {
	// Enabled 是否在无法解析上游重置时间时应用默认429回避
	Enabled bool `json:"enabled"`
	// CooldownSeconds 默认回避时长（秒）
	CooldownSeconds int `json:"cooldown_seconds"`
	// AutoDisableEnabled 是否在连续 429/502 达到阈值后关闭 OpenAI OAuth 账号调度
	AutoDisableEnabled bool `json:"auto_disable_enabled"`
	// AutoDisableThreshold 连续失败阈值
	AutoDisableThreshold int `json:"auto_disable_threshold"`
	// AutoDisableQuotaCheckEnabled 是否要求实时额度查询确认主 Codex 额度已限额后再关闭调度
	AutoDisableQuotaCheckEnabled bool `json:"auto_disable_quota_check_enabled"`
	// AutoEnableAfterQuotaResetEnabled 是否在已确认的主 Codex 额度倒计时结束后自动恢复账号调度
	AutoEnableAfterQuotaResetEnabled bool `json:"auto_enable_after_quota_reset_enabled"`
	// AutoEnableWhenQuotaAvailableEnabled 是否在主动额度查询确认仍有主 Codex 额度时自动恢复账号调度
	AutoEnableWhenQuotaAvailableEnabled bool `json:"auto_enable_when_quota_available_enabled"`
}

// OAuth401CleanupSettings controls deletion of direct OAuth credential
// accounts after an upstream 401 or OpenAI 402 workspace deactivation observed
// by the model gateway.
type OAuth401CleanupSettings struct {
	Enabled             bool `json:"enabled"`
	RevokeSameWorkspace bool `json:"revoke_same_workspace"`
}

// GlobalTempUnschedulableSettings controls temporary account scheduling pauses globally.
type GlobalTempUnschedulableSettings struct {
	Enabled bool `json:"enabled"`
}

// DefaultOverloadCooldownSettings 返回默认的过载冷却配置（启用，10分钟）
func DefaultOverloadCooldownSettings() *OverloadCooldownSettings {
	return &OverloadCooldownSettings{
		Enabled:         true,
		CooldownMinutes: 10,
	}
}

// DefaultRateLimit429CooldownSettings 返回默认的429回避配置（启用，5秒）
// OpenAIImagesOAuthUnavailableCooldownSettings controls how long an OAuth account's image capability is paused when unavailable.
type OpenAIImagesOAuthUnavailableCooldownSettings struct {
	CooldownMinutes int `json:"cooldown_minutes"`
}

const (
	openAIImagesOAuthUnavailableDefaultCooldownMinutes = 30
	openAIImagesOAuthUnavailableMaxCooldownMinutes     = 120
)

func DefaultOpenAIImagesOAuthUnavailableCooldownSettings() *OpenAIImagesOAuthUnavailableCooldownSettings {
	return &OpenAIImagesOAuthUnavailableCooldownSettings{CooldownMinutes: openAIImagesOAuthUnavailableDefaultCooldownMinutes}
}

func DefaultRateLimit429CooldownSettings() *RateLimit429CooldownSettings {
	return &RateLimit429CooldownSettings{
		Enabled:                             true,
		CooldownSeconds:                     5,
		AutoDisableEnabled:                  false,
		AutoDisableThreshold:                3,
		AutoDisableQuotaCheckEnabled:        false,
		AutoEnableAfterQuotaResetEnabled:    false,
		AutoEnableWhenQuotaAvailableEnabled: false,
	}
}

func DefaultOAuth401CleanupSettings() *OAuth401CleanupSettings {
	return &OAuth401CleanupSettings{Enabled: false}
}

// DefaultBetaPolicySettings 返回默认的 Beta 策略配置
//
// context-1m-2025-08-07 的默认策略：
//   - 仅 claude-sonnet-5 及后续版本（如 claude-sonnet-5-*）在上游默认支持 1M 上下文。
//   - Sonnet 4.x 及以下、Opus、Haiku 上游都不支持该 beta，透传上去会被上游 400 或降级。
//   - 因此默认对 sonnet-5* 放行、其余全部过滤，与上游能力保持一致。
//
// 白名单需要覆盖每个上游路径的模型 ID 变形：
//   - 直连 Anthropic API（OAuth mimic / API Key / SetupToken）：模型保持客户端原样
//     （如 "claude-sonnet-5"、"claude-sonnet-5-YYYYMMDD"、"claude-sonnet-5-thinking"）。
//   - Vertex AI：normalizeVertexAnthropicModelID 会把 "-YYYYMMDD" 后缀转成 "@YYYYMMDD"
//     （如 "claude-sonnet-5@YYYYMMDD"）。
//   - AWS Bedrock：ResolveBedrockModelID 会输出带跨区域前缀的模型 ID
//     （us./eu./apac./jp./au./us-gov./global. 或无前缀的 "anthropic." 形式）。
//
// 白名单只用后缀通配符（matchModelPattern 语义），因此每个路径都需要显式列出前缀。
// 精确匹配 "claude-sonnet-5" + 后缀 "-*" 与 "@*"，可覆盖直连/Vertex 场景，同时避免误伤
// 未来可能出现的 "claude-sonnet-50" 或 "claude-sonnet-5.x" 之类的意外命名。
func DefaultBetaPolicySettings() *BetaPolicySettings {
	return &BetaPolicySettings{
		Rules: []BetaPolicyRule{
			{
				BetaToken: "fast-mode-2026-02-01",
				Action:    BetaPolicyActionFilter,
				Scope:     BetaPolicyScopeAll,
			},
			{
				BetaToken: "context-1m-2025-08-07",
				Action:    BetaPolicyActionPass,
				Scope:     BetaPolicyScopeAll,
				ModelWhitelist: []string{
					// 直连 Anthropic API（客户端请求 model 原样）
					"claude-sonnet-5",
					"claude-sonnet-5-*",
					// Vertex AI 走 normalizeVertexAnthropicModelID 后 "@YYYYMMDD" 格式
					"claude-sonnet-5@*",
					// AWS Bedrock cross-region inference profile
					"us.anthropic.claude-sonnet-5*",
					"eu.anthropic.claude-sonnet-5*",
					"apac.anthropic.claude-sonnet-5*",
					"jp.anthropic.claude-sonnet-5*",
					"au.anthropic.claude-sonnet-5*",
					"us-gov.anthropic.claude-sonnet-5*",
					"global.anthropic.claude-sonnet-5*",
					// AWS Bedrock 无 cross-region 前缀
					"anthropic.claude-sonnet-5*",
				},
				FallbackAction: BetaPolicyActionFilter,
			},
		},
	}
}

// OpenAI Fast Policy 策略常量
// OpenAI 的 "fast 模式" 通过请求体中的 service_tier 字段识别：
//   - "priority"（客户端可传 "fast"，归一化为 "priority"）：fast 模式
//   - "flex"：低优先级模式
//   - 省略：normal 默认
//
// 本策略复用 BetaPolicyAction*/BetaPolicyScope* 常量语义，只是匹配键从
// anthropic-beta header 换成 body 的 service_tier 字段。
const (
	OpenAIFastTierAny       = "all"      // 匹配任意已识别的 service_tier
	OpenAIFastTierPriority  = "priority" // 仅匹配 fast（priority）
	OpenAIFastTierUltrafast = "ultrafast"
	OpenAIFastTierFlex      = "flex" // 仅匹配 flex

	// OpenAIFastPolicyActionForcePriority 会保留 service_tier 字段并强制写成
	// priority，用于把 flex/auto/default/scale 等已识别 tier 收敛为 fast。
	OpenAIFastPolicyActionForcePriority = "force_priority"
)

// OpenAIFastPolicyRule 单条 OpenAI fast/flex 策略规则
type OpenAIFastPolicyRule struct {
	ServiceTier          string   `json:"service_tier"`                     // "priority" | "flex" | "auto" | "default" | "scale" | "all"
	Action               string   `json:"action"`                           // "pass" | "filter" | "block" | "force_priority"
	Scope                string   `json:"scope"`                            // "all" | "oauth" | "apikey" | "bedrock"
	UserIDs              []int64  `json:"user_ids,omitempty"`               // 空=所有 Sub2API 用户；非空=仅指定 API Key 所属用户
	ErrorMessage         string   `json:"error_message,omitempty"`          // 自定义错误消息 (action=block 时生效)
	ModelWhitelist       []string `json:"model_whitelist,omitempty"`        // 模型匹配模式列表（为空=对所有模型生效）
	FallbackAction       string   `json:"fallback_action,omitempty"`        // 未匹配白名单的模型的处理方式
	FallbackErrorMessage string   `json:"fallback_error_message,omitempty"` // 未匹配白名单时的自定义错误消息 (fallback_action=block 时生效)
}

// OpenAIFastPolicySettings OpenAI fast 策略配置
type OpenAIFastPolicySettings struct {
	Rules []OpenAIFastPolicyRule `json:"rules"`
}

// DefaultOpenAIFastPolicySettings 返回默认的 OpenAI fast 策略配置。
// 默认不配置任何规则，保留 OpenAI 上游 service_tier 语义；管理员如需
// 限制 priority/flex，可以在 admin UI 中显式配置 filter 或 block 规则。
func DefaultOpenAIFastPolicySettings() *OpenAIFastPolicySettings {
	return &OpenAIFastPolicySettings{
		Rules: []OpenAIFastPolicyRule{},
	}
}
