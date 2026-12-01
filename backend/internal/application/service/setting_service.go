package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"golang.org/x/sync/singleflight"
)

var (
	ErrRegistrationDisabled   = infraerrors.Forbidden("REGISTRATION_DISABLED", "registration is currently disabled")
	ErrSettingNotFound        = infraerrors.NotFound("SETTING_NOT_FOUND", "setting not found")
	ErrDefaultSubGroupInvalid = infraerrors.BadRequest(
		"DEFAULT_SUBSCRIPTION_GROUP_INVALID",
		"default subscription group must exist and be subscription type",
	)
	ErrDefaultSubGroupDuplicate = infraerrors.BadRequest(
		"DEFAULT_SUBSCRIPTION_GROUP_DUPLICATE",
		"default subscription group cannot be duplicated",
	)
)

type SettingRepository interface {
	Get(ctx context.Context, key string) (*Setting, error)
	GetValue(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
	GetMultiple(ctx context.Context, keys []string) (map[string]string, error)
	SetMultiple(ctx context.Context, settings map[string]string) error
	GetAll(ctx context.Context) (map[string]string, error)
	Delete(ctx context.Context, key string) error
}

// DefaultSubscriptionGroupReader validates group references used by default subscriptions.
type DefaultSubscriptionGroupReader interface {
	GetByID(ctx context.Context, id int64) (*Group, error)
}

// WebSearchManagerBuilder creates a websearch.Manager from config (injected by infra layer).
// proxyURLs maps proxy ID to resolved URL for provider-level proxy support.
type WebSearchManagerBuilder func(cfg *WebSearchEmulationConfig, proxyURLs map[int64]string)

type SchedulerEngineSwitcher interface {
	SetSchedulerV2Enabled(ctx context.Context, enabled bool, candidateLimit, scanLimit int) error
	SchedulerEngineState(ctx context.Context) SchedulerEngineState
	ConfigureSchedulerV2Limits(ctx context.Context, candidateLimit, scanLimit int) error
	SchedulerV2Limits() (candidateLimit, scanLimit int)
}

// SettingService 系统设置服务
type SettingService struct {
	settingRepo                 SettingRepository
	defaultSubGroupReader       DefaultSubscriptionGroupReader
	proxyRepo                   ProxyRepository // for resolving websearch provider proxy URLs
	cfg                         *config.Config
	onUpdate                    func() // Callback when settings are updated (for cache invalidation)
	version                     string // Application version
	webSearchManagerBuilder     WebSearchManagerBuilder
	schedulerEngineSwitcher     SchedulerEngineSwitcher
	clientIPResolver            *ip.Resolver
	antigravityUAVersionCache   atomic.Value // *cachedAntigravityUserAgentVersion
	antigravityUAVersionSF      singleflight.Group
	openAICodexUACache          atomic.Value // *cachedOpenAICodexUserAgent
	openAICodexUASF             singleflight.Group
	openAICodexVersionCache     atomic.Value // *cachedOpenAICodexClientVersion
	openAICodexVersionSF        singleflight.Group
	openAILocationCache         atomic.Pointer[cachedOpenAILocationSettings]
	openAILocationSettingsMu    sync.Mutex
	codexRestrictionPolicyCache atomic.Value // *cachedCodexRestrictionPolicy
	codexRestrictionPolicySF    singleflight.Group
	openAIRequestTimezoneCache  atomic.Pointer[cachedOpenAIRequestTimezoneSettings]
	openAIRequestTimezoneMu     sync.Mutex
	openAIImagesModeCache       atomic.Pointer[cachedOpenAIImagesMode]
	openAIImagesModeMu          sync.Mutex
	imageSchedulingCache        atomic.Pointer[cachedImageSchedulingSettings]
	imageSchedulingMu           sync.Mutex
	adminAPIKeyMu               sync.Mutex

	registrationEmailBlacklistMu    sync.Mutex
	registrationEmailBlacklistCache atomic.Value // *registrationEmailBlacklistIndex
	registrationEmailBlacklistSF    singleflight.Group

	cyberSessionBlockRuntimeCache atomic.Value // *cachedCyberSessionBlockRuntime
	cyberSessionBlockRuntimeSF    singleflight.Group

	// Support chat is an opt-in feature. Cache the switch so every chat route
	// does not perform a database read, and fail closed if the setting cannot be
	// read.
	supportChatCacheMu sync.Mutex
	supportChatCache   atomic.Value // *cachedSupportChatEnabled
	supportChatSF      singleflight.Group

	// Channel monitor public sharing is polled by anonymous clients. Keep the
	// opt-in switches off the request-path database while preserving fail-closed
	// behavior when the control plane is unavailable.
	channelMonitorPublicShareCacheMu sync.Mutex
	channelMonitorPublicShareCache   atomic.Value // *cachedChannelMonitorPublicShareRuntime
	channelMonitorPublicShareSF      singleflight.Group

	// panelRateLimitCache 面板 API 限流配置进程内缓存（*cachedPanelRateLimitSettings）。
	// 面板每个认证请求都会读取，禁止在热路径上直接访问 DB。
	panelRateLimitCache           atomic.Value
	panelRateLimitRefreshInFlight atomic.Bool
	panelRateLimitRefreshRetryAt  atomic.Int64
	panelRateLimitLastLogAt       atomic.Int64
	panelRateLimitRevision        atomic.Uint64

	// openAIQuotaAutoPauseSettingsCache holds the most recently observed quota auto-pause
	// settings. GetOpenAIQuotaAutoPauseSettings reads this atomic.Value on the request hot
	// path without ever blocking on the DB; when the cached entry expires, a background
	// goroutine refreshes it via openAIQuotaAutoPauseSettingsSF (stale-while-revalidate).
	// This per-service field also gives tests natural isolation — each SettingService
	// instance owns its own cache, no shared package-level state.
	openAIQuotaAutoPauseSettingsCache atomic.Value // *cachedOpenAIQuotaAutoPauseSettings
	openAIQuotaAutoPauseSettingsSF    singleflight.Group

	globalTempUnschedulableEnabled atomic.Bool
	globalTempUnschedulableLoaded  atomic.Int64
	globalTempUnschedulableSF      singleflight.Group

	streamModePerformanceEnabled atomic.Bool
	streamModePerformanceLoaded  atomic.Int64
	streamModePerformanceSF      singleflight.Group

	openAIWSModeRouterV2Enabled atomic.Bool
	openAIWSModeRouterV2Loaded  atomic.Int64
	openAIWSModeRouterV2SF      singleflight.Group

	// OpenAI OAuth force-relay settings are read on every Codex model request.
	// Keep this cache per SettingService so tests and multiple application
	// instances never share a stale relay target.
	openAIOAuthForceRelayCache atomic.Value // *cachedOpenAIOAuthForceRelaySettings
	openAIOAuthForceRelaySF    singleflight.Group

	openAIAuxiliaryCache atomic.Pointer[cachedOpenAIAuxiliarySettings]
	openAIAuxiliaryMu    sync.Mutex

	codexSimulationSettings         atomic.Pointer[CodexSimulationSettings]
	codexSimulationSettingsRevision atomic.Uint64
	codexSimulationSettingsMu       sync.Mutex
	codexSimulationSettingsLoadMu   sync.Mutex
	codexSimulationSettingsSyncOnce sync.Once

	streamResponseHeaderTimeoutDegradationEnabled atomic.Bool
	streamResponseHeaderTimeoutSeconds            atomic.Int64
	streamResponseHeaderTimeoutLoaded             atomic.Int64
	streamResponseHeaderTimeoutRefreshInFlight    atomic.Bool
	streamResponseHeaderTimeoutRevision           atomic.Uint64
	streamResponseHeaderTimeoutSF                 singleflight.Group
	openAIStreamRuntimeSettings                   atomic.Pointer[OpenAIStreamRuntimeSettings]

	cnyPricingCache atomic.Pointer[cachedCNYPricing]
	cnyPricingGen   atomic.Uint64
	cnyPricingMu    sync.Mutex
	cnyPricingSF    singleflight.Group

	thinkingDisplayModeCache    atomic.Value // string
	thinkingDisplayModeLoaded   atomic.Int64
	thinkingDisplayModeRevision atomic.Uint64
	thinkingDisplayModeSF       singleflight.Group

	betaPolicyRuntimeCache    atomic.Pointer[BetaPolicySettings]
	betaPolicyRuntimeLoaded   atomic.Int64
	betaPolicyRuntimeRevision atomic.Uint64
	betaPolicyRuntimeMu       sync.Mutex
	betaPolicyRuntimeSF       singleflight.Group

	requestPriorityAdmissionSettings     atomic.Pointer[RequestPriorityAdmissionSettings]
	requestPriorityAdmissionSinkMu       sync.RWMutex
	requestPriorityAdmissionSettingsSink func(RequestPriorityAdmissionSettings)
	requestPriorityAdmissionSyncMu       sync.Mutex
	requestPriorityAdmissionSync         *requestPriorityAdmissionSyncState

	// ipv6EgressRuntimeSink lets the egress module converge sidecar state when
	// the administrator toggles the persisted master switch. It is optional so
	// lightweight service tests and setup-mode callers remain independent.
	ipv6EgressRuntimeSinkMu sync.RWMutex
	ipv6EgressRuntimeSink   func(bool)
	ipv6EgressRuntimeSet    atomic.Bool
	ipv6EgressRuntimeLast   atomic.Bool
}

// DefaultPlatformQuotaSetting 单 platform 三档限额（nil = 沿用上层；0 = 显式禁用；>0 = 上限）
type DefaultPlatformQuotaSetting struct {
	DailyLimitUSD   *float64 `json:"daily"`
	WeeklyLimitUSD  *float64 `json:"weekly"`
	MonthlyLimitUSD *float64 `json:"monthly"`
}

func (q *DefaultPlatformQuotaSetting) HasAnyLimit() bool {
	return q != nil && (q.DailyLimitUSD != nil || q.WeeklyLimitUSD != nil || q.MonthlyLimitUSD != nil)
}

type ProviderDefaultGrantSettings struct {
	Balance          float64
	Concurrency      int
	Subscriptions    []DefaultSubscriptionSetting
	GrantOnSignup    bool
	GrantOnFirstBind bool
	PlatformQuotas   map[string]*DefaultPlatformQuotaSetting // key = platform name
}

type AuthSourceDefaultSettings struct {
	Email                        ProviderDefaultGrantSettings
	LinuxDo                      ProviderDefaultGrantSettings
	OIDC                         ProviderDefaultGrantSettings
	WeChat                       ProviderDefaultGrantSettings
	GitHub                       ProviderDefaultGrantSettings
	Google                       ProviderDefaultGrantSettings
	DingTalk                     ProviderDefaultGrantSettings
	ForceEmailOnThirdPartySignup bool
}

type authSourceDefaultKeySet struct {
	// source 是 auth source 标识（如 "email"、"github"），仅用于 parse 时
	// slog.Warn 诊断输出，不再参与 key 拼接（platformQuotas 字段已存完整 key）。
	source           string
	balance          string
	concurrency      string
	subscriptions    string
	grantOnSignup    string
	grantOnFirstBind string
	platformQuotas   string // SettingKeyAuthSourcePlatformQuotas(source)
}

var (
	emailAuthSourceDefaultKeys = authSourceDefaultKeySet{
		source:           "email",
		balance:          SettingKeyAuthSourceDefaultEmailBalance,
		concurrency:      SettingKeyAuthSourceDefaultEmailConcurrency,
		subscriptions:    SettingKeyAuthSourceDefaultEmailSubscriptions,
		grantOnSignup:    SettingKeyAuthSourceDefaultEmailGrantOnSignup,
		grantOnFirstBind: SettingKeyAuthSourceDefaultEmailGrantOnFirstBind,
		platformQuotas:   SettingKeyAuthSourcePlatformQuotas("email"),
	}
	linuxDoAuthSourceDefaultKeys = authSourceDefaultKeySet{
		source:           "linuxdo",
		balance:          SettingKeyAuthSourceDefaultLinuxDoBalance,
		concurrency:      SettingKeyAuthSourceDefaultLinuxDoConcurrency,
		subscriptions:    SettingKeyAuthSourceDefaultLinuxDoSubscriptions,
		grantOnSignup:    SettingKeyAuthSourceDefaultLinuxDoGrantOnSignup,
		grantOnFirstBind: SettingKeyAuthSourceDefaultLinuxDoGrantOnFirstBind,
		platformQuotas:   SettingKeyAuthSourcePlatformQuotas("linuxdo"),
	}
	oidcAuthSourceDefaultKeys = authSourceDefaultKeySet{
		source:           "oidc",
		balance:          SettingKeyAuthSourceDefaultOIDCBalance,
		concurrency:      SettingKeyAuthSourceDefaultOIDCConcurrency,
		subscriptions:    SettingKeyAuthSourceDefaultOIDCSubscriptions,
		grantOnSignup:    SettingKeyAuthSourceDefaultOIDCGrantOnSignup,
		grantOnFirstBind: SettingKeyAuthSourceDefaultOIDCGrantOnFirstBind,
		platformQuotas:   SettingKeyAuthSourcePlatformQuotas("oidc"),
	}
	weChatAuthSourceDefaultKeys = authSourceDefaultKeySet{
		source:           "wechat",
		balance:          SettingKeyAuthSourceDefaultWeChatBalance,
		concurrency:      SettingKeyAuthSourceDefaultWeChatConcurrency,
		subscriptions:    SettingKeyAuthSourceDefaultWeChatSubscriptions,
		grantOnSignup:    SettingKeyAuthSourceDefaultWeChatGrantOnSignup,
		grantOnFirstBind: SettingKeyAuthSourceDefaultWeChatGrantOnFirstBind,
		platformQuotas:   SettingKeyAuthSourcePlatformQuotas("wechat"),
	}
	gitHubAuthSourceDefaultKeys = authSourceDefaultKeySet{
		source:           "github",
		balance:          SettingKeyAuthSourceDefaultGitHubBalance,
		concurrency:      SettingKeyAuthSourceDefaultGitHubConcurrency,
		subscriptions:    SettingKeyAuthSourceDefaultGitHubSubscriptions,
		grantOnSignup:    SettingKeyAuthSourceDefaultGitHubGrantOnSignup,
		grantOnFirstBind: SettingKeyAuthSourceDefaultGitHubGrantOnFirstBind,
		platformQuotas:   SettingKeyAuthSourcePlatformQuotas("github"),
	}
	googleAuthSourceDefaultKeys = authSourceDefaultKeySet{
		source:           "google",
		balance:          SettingKeyAuthSourceDefaultGoogleBalance,
		concurrency:      SettingKeyAuthSourceDefaultGoogleConcurrency,
		subscriptions:    SettingKeyAuthSourceDefaultGoogleSubscriptions,
		grantOnSignup:    SettingKeyAuthSourceDefaultGoogleGrantOnSignup,
		grantOnFirstBind: SettingKeyAuthSourceDefaultGoogleGrantOnFirstBind,
		platformQuotas:   SettingKeyAuthSourcePlatformQuotas("google"),
	}
	dingTalkAuthSourceDefaultKeys = authSourceDefaultKeySet{
		source:           "dingtalk",
		balance:          SettingKeyAuthSourceDefaultDingTalkBalance,
		concurrency:      SettingKeyAuthSourceDefaultDingTalkConcurrency,
		subscriptions:    SettingKeyAuthSourceDefaultDingTalkSubscriptions,
		grantOnSignup:    SettingKeyAuthSourceDefaultDingTalkGrantOnSignup,
		grantOnFirstBind: SettingKeyAuthSourceDefaultDingTalkGrantOnFirstBind,
		platformQuotas:   SettingKeyAuthSourcePlatformQuotas("dingtalk"),
	}
)

const (
	defaultAuthSourceBalance     = 0
	defaultAuthSourceConcurrency = 5
	defaultWeChatConnectMode     = "open"
	defaultWeChatConnectScopes   = "snsapi_login"
	defaultWeChatConnectFrontend = "/auth/wechat/callback"
	defaultGitHubOAuthAuthorize  = "https://github.com/login/oauth/authorize"
	defaultGitHubOAuthToken      = "https://github.com/login/oauth/access_token"
	defaultGitHubOAuthUserInfo   = "https://api.github.com/user"
	defaultGitHubOAuthEmails     = "https://api.github.com/user/emails"
	defaultGitHubOAuthScopes     = "read:user user:email"
	defaultGitHubOAuthFrontend   = "/auth/oauth/callback"
	defaultGoogleOAuthAuthorize  = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultGoogleOAuthToken      = "https://oauth2.googleapis.com/token"
	defaultGoogleOAuthUserInfo   = "https://openidconnect.googleapis.com/v1/userinfo"
	defaultGoogleOAuthScopes     = "openid email profile"
	defaultGoogleOAuthFrontend   = "/auth/oauth/callback"
	defaultLoginAgreementMode    = "modal"
	defaultLoginAgreementDate    = "2026-03-31"
)

// NewSettingService 创建系统设置服务实例
func NewSettingService(settingRepo SettingRepository, cfg *config.Config) *SettingService {
	svc := &SettingService{
		settingRepo: settingRepo,
		cfg:         cfg,
	}
	// Preserve existing behavior until a persisted setting is loaded.
	svc.globalTempUnschedulableEnabled.Store(true)
	svc.streamResponseHeaderTimeoutDegradationEnabled.Store(true)
	svc.streamResponseHeaderTimeoutSeconds.Store(DefaultStreamResponseHeaderTimeoutSeconds)
	defaultStreamSettings := svc.defaultStreamTimeoutSettings()
	svc.cacheStreamTimeoutRuntime(defaultStreamSettings)
	svc.thinkingDisplayModeCache.Store(ThinkingDisplayModeDisplayOnly)
	svc.requestPriorityAdmissionSettings.Store(defaultRequestPriorityAdmissionSettings())
	codexSimulationSettings := svc.defaultCodexSimulationSettings()
	svc.codexSimulationSettings.Store(&codexSimulationSettings)
	codexsimulation.SetCLevelEnabled(codexSimulationSettings.CLevelSimulationEnabled)
	codexsimulation.SetExperimentalTransportEnabled(codexSimulationSettings.ExperimentalTransportEnabled)
	codexsimulation.SetPrewarmContinuationEnabled(codexSimulationSettings.CodexPrewarmContinuationForceEnabled)
	codexsimulation.SetPrewarmRoleRewriteDisabled(codexSimulationSettings.CodexPrewarmRoleRewriteDisabled)
	if cfg != nil {
		svc.openAIWSModeRouterV2Enabled.Store(cfg.Gateway.OpenAIWS.ModeRouterV2Enabled)
	}
	svc.openAIWSModeRouterV2Loaded.Store(time.Now().UnixNano())
	return svc
}

// SetDefaultSubscriptionGroupReader injects an optional group reader for default subscription validation.
func (s *SettingService) SetDefaultSubscriptionGroupReader(reader DefaultSubscriptionGroupReader) {
	s.defaultSubGroupReader = reader
}

// SetProxyRepository injects a proxy repo for resolving websearch provider proxy URLs.
func (s *SettingService) SetProxyRepository(repo ProxyRepository) {
	s.proxyRepo = repo
}

func (s *SettingService) SetSchedulerEngineSwitcher(switcher SchedulerEngineSwitcher) {
	s.schedulerEngineSwitcher = switcher
}

func (s *SettingService) SetClientIPResolver(resolver *ip.Resolver) {
	s.clientIPResolver = resolver
}

// SetIPv6EgressRuntimeSink registers the side-effect hook used to stop HE
// tunnel resources when the persisted administrator switch is disabled.
func (s *SettingService) SetIPv6EgressRuntimeSink(sink func(bool)) {
	if s == nil {
		return
	}
	s.ipv6EgressRuntimeSinkMu.Lock()
	s.ipv6EgressRuntimeSink = sink
	s.ipv6EgressRuntimeSinkMu.Unlock()
	if sink != nil && s.cfg != nil {
		// Apply the current snapshot immediately. This also cleans up a stale
		// HE tunnel after a restart where the persisted switch is already off.
		enabled := s.cfg.IPv6Egress.IsEnabled()
		s.ipv6EgressRuntimeLast.Store(enabled)
		s.ipv6EgressRuntimeSet.Store(true)
		sink(enabled)
	}
}

func (s *SettingService) syncIPv6EgressRuntime(enabled, notify bool) {
	if s == nil {
		return
	}
	if s.cfg != nil {
		s.cfg.IPv6Egress.SetRuntimeEnabled(enabled)
	}
	first := !s.ipv6EgressRuntimeSet.Swap(true)
	previous := s.ipv6EgressRuntimeLast.Swap(enabled)
	if !notify || (!first && previous == enabled) {
		return
	}
	s.notifyIPv6EgressRuntime(enabled)
}

func (s *SettingService) notifyIPv6EgressRuntime(enabled bool) {
	if s == nil {
		return
	}
	s.ipv6EgressRuntimeSinkMu.RLock()
	sink := s.ipv6EgressRuntimeSink
	s.ipv6EgressRuntimeSinkMu.RUnlock()
	if sink != nil {
		sink(enabled)
	}
}

// LoadIPv6EgressRuntime loads only the persisted master switch. It is used by
// bootstrap wiring before background workers and the HE sidecar sink start.
// A missing row intentionally falls back to the legacy deployment value.
func (s *SettingService) LoadIPv6EgressRuntime(ctx context.Context) error {
	if s == nil || s.cfg == nil || s.settingRepo == nil {
		return nil
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyIPv6EgressUIEnabled)
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			return nil
		}
		return err
	}
	s.syncIPv6EgressRuntime(strings.EqualFold(strings.TrimSpace(raw), "true"), false)
	return nil
}

// GetAllSettings 获取所有系统设置
func (s *SettingService) GetAllSettings(ctx context.Context) (*SystemSettings, error) {
	settings, err := s.settingRepo.GetAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("get all settings: %w", err)
	}

	result := s.parseSettings(settings)
	if s.clientIPResolver != nil {
		result.ClientIPResolutionStatus = s.clientIPResolver.Status()
	}
	if s.schedulerEngineSwitcher != nil {
		state := s.schedulerEngineSwitcher.SchedulerEngineState(ctx)
		result.SchedulerV2Enabled = state.V2Enabled()
		result.SchedulerV2Status = state.Status
		result.SchedulerV2Error = state.LastError
		if ValidateSchedulerV2Limits(state.CandidateLimit, state.ScanLimit) == nil {
			result.SchedulerV2CandidateLimit = state.CandidateLimit
			result.SchedulerV2ScanLimit = state.ScanLimit
		}
	}
	return result, nil
}

// SetOnUpdateCallback sets a callback function to be called when settings are updated
// This is used for cache invalidation (e.g., HTML cache in frontend server)
func (s *SettingService) SetOnUpdateCallback(callback func()) {
	s.onUpdate = callback
}

// SetVersion sets the application version for injection into public settings
func (s *SettingService) SetVersion(version string) {
	s.version = version
}

// getStringOrDefault 获取字符串值或默认值
func (s *SettingService) getStringOrDefault(settings map[string]string, key, defaultValue string) string {
	if value, ok := settings[key]; ok && value != "" {
		return value
	}
	return defaultValue
}
