package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/liveattestation"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	xxhash "github.com/cespare/xxhash/v2"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

// OpenAI allowed headers whitelist (for non-passthrough).
var openaiAllowedHeaders = map[string]bool{
	"accept-language":                       true,
	"content-type":                          true,
	"conversation_id":                       true,
	"openai-beta":                           true,
	"session-id":                            true,
	"user-agent":                            true,
	"originator":                            true,
	"session_id":                            true,
	"thread-id":                             true,
	"x-client-request-id":                   true,
	"x-codex-beta-features":                 true,
	"x-codex-installation-id":               true,
	"x-codex-turn-state":                    true,
	"x-codex-turn-metadata":                 true,
	"x-codex-window-id":                     true,
	"x-responsesapi-include-timing-metrics": true,
	gatewayprotocol.ResponsesLiteHeaderKey:  true,
}

// OpenAI passthrough allowed headers whitelist.
// 透传模式下仅放行这些低风险请求头，避免将非标准/环境噪声头传给上游触发风控。
var openaiPassthroughAllowedHeaders = map[string]bool{
	"accept":                                true,
	"accept-language":                       true,
	"content-type":                          true,
	"conversation_id":                       true,
	"session-id":                            true,
	"openai-beta":                           true,
	"user-agent":                            true,
	"originator":                            true,
	"session_id":                            true,
	"thread-id":                             true,
	"x-client-request-id":                   true,
	"x-codex-beta-features":                 true,
	"x-codex-installation-id":               true,
	"x-codex-turn-state":                    true,
	"x-codex-turn-metadata":                 true,
	"x-codex-window-id":                     true,
	"x-responsesapi-include-timing-metrics": true,
	gatewayprotocol.ResponsesLiteHeaderKey:  true,
}

// codex_cli_only 拒绝时记录的请求头白名单（仅用于诊断日志，不参与上游透传）
var codexCLIOnlyDebugHeaderWhitelist = []string{
	"User-Agent",
	"Content-Type",
	"Accept",
	"Accept-Language",
	"OpenAI-Beta",
	"Originator",
	"Session_ID",
	"Conversation_ID",
	"X-Request-ID",
	"X-Client-Request-ID",
	"X-Forwarded-For",
	"X-Real-IP",
}

// SetActualOpenAIUpstreamEndpoint records the endpoint selected by the current
// forwarding attempt. It covers error paths where no OpenAIForwardResult is
// available for usage and operations logging.
func SetActualOpenAIUpstreamEndpoint(c *gin.Context, endpoint string) {
	if c == nil {
		return
	}
	if endpoint = strings.TrimSpace(endpoint); endpoint != "" {
		c.Set(appsettings.OpenAIUpstreamEndpointContextKey, endpoint)
	}
}

// ClearActualOpenAIUpstreamEndpoint clears the endpoint recorded by a previous
// account attempt. Handlers reuse one Gin context across failover attempts, so
// stale runtime state must not leak into error and usage observability.
func ClearActualOpenAIUpstreamEndpoint(c *gin.Context) {
	if c == nil {
		return
	}
	c.Set(appsettings.OpenAIUpstreamEndpointContextKey, "")
}

// GetActualOpenAIUpstreamEndpoint returns the endpoint recorded by the latest
// forwarding attempt in this request.
func GetActualOpenAIUpstreamEndpoint(c *gin.Context) string {
	if c == nil {
		return ""
	}
	value, exists := c.Get(appsettings.OpenAIUpstreamEndpointContextKey)
	if !exists {
		return ""
	}
	endpoint, _ := value.(string)
	return strings.TrimSpace(endpoint)
}

type OpenAICompatibilityFallbackMetricsSnapshot struct {
	SessionHashLegacyReadFallbackTotal int64   `json:"session_hash_legacy_read_fallback_total"`
	SessionHashLegacyReadFallbackHit   int64   `json:"session_hash_legacy_read_fallback_hit"`
	SessionHashLegacyDualWriteTotal    int64   `json:"session_hash_legacy_dual_write_total"`
	SessionHashLegacyReadHitRate       float64 `json:"session_hash_legacy_read_hit_rate"`

	MetadataLegacyFallbackIsMaxTokensOneHaikuTotal int64 `json:"metadata_legacy_fallback_is_max_tokens_one_haiku_total"`
	MetadataLegacyFallbackThinkingEnabledTotal     int64 `json:"metadata_legacy_fallback_thinking_enabled_total"`
	MetadataLegacyFallbackPrefetchedStickyAccount  int64 `json:"metadata_legacy_fallback_prefetched_sticky_account_total"`
	MetadataLegacyFallbackPrefetchedStickyGroup    int64 `json:"metadata_legacy_fallback_prefetched_sticky_group_total"`
	MetadataLegacyFallbackSingleAccountRetryTotal  int64 `json:"metadata_legacy_fallback_single_account_retry_total"`
	MetadataLegacyFallbackAccountSwitchCountTotal  int64 `json:"metadata_legacy_fallback_account_switch_count_total"`
	MetadataLegacyFallbackTotal                    int64 `json:"metadata_legacy_fallback_total"`
}

type openAIWSRetryMetrics struct {
	retryAttempts            atomic.Int64
	retryBackoffMs           atomic.Int64
	retryExhausted           atomic.Int64
	nonRetryableFastFallback atomic.Int64
}

type accountWriteThrottle struct {
	minInterval time.Duration
	mu          sync.Mutex
	lastByID    map[int64]time.Time
}

const maxAccountWriteThrottleEntries = 4096

func NewAccountWriteThrottle(minInterval time.Duration) *accountWriteThrottle {
	return &accountWriteThrottle{
		minInterval: minInterval,
		lastByID:    make(map[int64]time.Time),
	}
}

func (t *accountWriteThrottle) Allow(id int64, now time.Time) bool {
	if t == nil || id <= 0 || t.minInterval <= 0 {
		return true
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if last, ok := t.lastByID[id]; ok && now.Sub(last) < t.minInterval {
		return false
	}
	t.lastByID[id] = now

	if len(t.lastByID) > maxAccountWriteThrottleEntries {
		cutoff := now.Add(-4 * t.minInterval)
		for accountID, writtenAt := range t.lastByID {
			if writtenAt.Before(cutoff) {
				delete(t.lastByID, accountID)
			}
		}
		for len(t.lastByID) > maxAccountWriteThrottleEntries {
			var oldestID int64
			var oldestAt time.Time
			for accountID, writtenAt := range t.lastByID {
				if oldestID == 0 || writtenAt.Before(oldestAt) {
					oldestID = accountID
					oldestAt = writtenAt
				}
			}
			delete(t.lastByID, oldestID)
		}
	}

	return true
}

func (t *accountWriteThrottle) Delete(id int64) {
	if t == nil || id <= 0 {
		return
	}
	t.mu.Lock()
	delete(t.lastByID, id)
	t.mu.Unlock()
}

var defaultOpenAICodexSnapshotPersistThrottle = NewAccountWriteThrottle(appsettings.OpenAICodexSnapshotPersistMinInterval)

// OpenAIGatewayService handles OpenAI API gateway operations
type OpenAIGatewayService struct {
	openaiVideoStoreOnce       sync.Once
	openaiVideoStore           *openaivideo.Store
	openaiVideoOptInCache      openAIVideoGroupOptInCache
	videoTools                 videoToolCache
	modelAvailabilityDiagCache modelAvailabilityDiagnosisCache
	accountRepo                ports.AccountRepository
	usageLogRepo               ports.UsageLogRepository
	usageBillingRepo           ports.UsageBillingRepository
	userRepo                   ports.UserRepository
	userSubRepo                ports.UserSubscriptionRepository
	cache                      ports.GatewayCache
	cfg                        *config.Config
	codexDetector              CodexClientRestrictionDetector
	schedulerSnapshot          GatewaySchedulerSnapshotReader
	concurrencyService         GatewayConcurrency
	billingService             GatewayBillingEngine
	rateLimitService           GatewayRateLimitPolicy
	billingCacheService        ports.GatewayBillingCache
	userGroupRateResolver      GatewayUserGroupRateResolver
	httpUpstream               ports.HTTPUpstream
	deferredService            GatewayLastUsedScheduler
	usageSync                  GatewayUsageActivityNotifier
	openAITokenProvider        GatewayOpenAITokenProvider
	grokTokenProvider          GatewayGrokTokenProvider
	toolCorrector              *CodexToolCorrector
	openaiWSResolver           openaiws.OpenAIWSProtocolResolver
	resolver                   GatewayModelPricingResolver
	channelService             GatewayChannelReader
	balanceNotifyService       GatewayBalanceNotifier
	settingService             GatewaySettingsReader
	proxyRepo                  ports.ProxyRepository
	codexAutoProbeLock         leaderlock.LeaderLockCache
	userPlatformQuotaRepo      ports.UserPlatformQuotaRepository
	customModelCapabilities    ports.CustomModelCapabilityResolver
	liveAttestation            liveattestation.Provider
	liveAttestationCipher      ports.SecretEncryptor
	liveBillingOnce            sync.Once
	liveBillingCancel          context.CancelFunc
	videoHoldSweepOnce         sync.Once
	videoHoldSweepCancel       context.CancelFunc

	openaiWSPoolOnce               sync.Once
	openaiWSStateStoreOnce         sync.Once
	codexSimulationStateStoreOnce  sync.Once
	openaiSchedulerOnce            sync.Once
	openaiProxyStreamCircuitOnce   sync.Once
	openaiWSPassthroughDialerOnce  sync.Once
	openaiModelTransientOnce       sync.Once
	openaiStreamDegradationOnce    sync.Once
	openaiContentSessionOnce       sync.Once
	openaiStreamDegradationOff     atomic.Bool
	agentIdentityTaskMu            sync.Mutex
	openaiWSPool                   *openaiws.OpenAIWSConnPool
	openaiWSStateStore             ports.OpenAIWSStateStore
	codexSimulationStateStore      *codexSimulationStateStore
	openaiScheduler                scheduler.OpenAIAccountScheduler
	openaiWSPassthroughDialer      openaiws.OpenAIWSClientDialer
	openaiAccountStats             *scheduler.OpenAIAccountRuntimeStats
	openaiModelTransient           *openAIAccountModelTransientState
	openaiStreamDegradation        *openAIStreamDegradationState
	openaiProxyStreamCircuit       *openAIProxyStreamCircuit
	openaiProxyStreamFailOpenLogAt atomic.Int64
	openaiContentSessions          *openAIContentSessionTracker
	openAIWorkspaceRoutingEnabled  bool
	openAIWorkspaceRoutingCache    sync.Map
	openAIWorkspaceRoutingSF       singleflight.Group
	openAILocationMu               sync.Mutex
	openAILocationSF               singleflight.Group
	openAILocationCache            map[string]openAILocationCacheEntry
	openAIIntegrityMu              sync.Mutex
	openAIIntegrityStates          map[string]openAIIntegrityBinding
	openAIDeviceCookieMu           sync.Mutex
	openAIDeviceCookies            map[string]openAIDeviceCookieBinding
	openAIDeviceCookieSF           singleflight.Group
	openAILenovoAttributionMu      sync.Mutex
	openAILenovoAttribution        map[int64]openAILenovoAttributionLocal
	openAILenovoAttributionActive  int
	sessionIDAdmissionCache        ports.OpenAISessionIDAdmissionCache
	oauthGatewayRateLimitCache     ports.OpenAIOAuthGatewayRateLimitCache
	sessionIDRateMetrics           *ops.OpenAISessionIDRateMetrics
	distillationCounterSource      distillationCounter

	openaiWSFallbackUntil               sync.Map // key: int64(accountID), value: time.Time
	openaiAccountRuntimeBlockUntil      sync.Map // key: int64(accountID), value: time.Time
	openaiAccountRuntimeBlockReason     sync.Map // key: int64(accountID), value: string
	openaiAccountRuntimeBlockLocks      sync.Map // key: int64(accountID), value: *sync.Mutex
	openaiAccountRuntimeBlockGeneration sync.Map // key: int64(accountID), value: uint64
	openaiAccountRuntimeBlockSequence   atomic.Uint64
	grokCredentialMutationLocks         sync.Map // key: int64(accountID), value: *sync.Mutex
	openaiAccountRuntimeTempUnsched     sync.Map // key: int64(accountID), value: struct{}
	openaiOAuth429WindowStartUnixNano   atomic.Int64
	openaiOAuth429WindowCount           atomic.Int64
	openaiWSRetryMetrics                openAIWSRetryMetrics
	responseHeaderFilter                *responseheaders.CompiledHeaderFilter
	codexSnapshotThrottle               *accountWriteThrottle
	tlsFPProfileService                 GatewayTLSProfileResolver
	codexModelsManifestCache            codexModelsManifestCache
	openaiCompatSessionResponses        boundedOpenAICompatSessionCache
	openaiCompatAnthropicDigestSessions boundedOpenAICompatSessionCache
	// Tracks the account that minted the latest turn-state for each downstream
	// API-key/session pair so failover cannot echo a known cross-account value.
	openaiCodexTurnStateOrigins   sync.Map
	openaiCodexTurnStateWrites    atomic.Uint64
	codexAutoTurnStateMu          sync.RWMutex
	codexAutoTurnStates           map[string]openAICodexAutoTurnStateBinding
	codexAutoProbeMu              sync.Mutex
	codexAutoProbeRunning         map[string]struct{} // survives target eviction and monitoring toggles
	codexAutoProbeTargets         map[string]openAICodexAutoProbeTarget
	codexAutoProbeOnce            sync.Once
	codexAutoProbeCancel          context.CancelFunc
	codexAutoProbeWG              sync.WaitGroup
	codexAutoProbeWorkers         sync.WaitGroup
	codexAutoProbeWakeOnce        sync.Once
	codexAutoProbeWake            chan struct{}
	codexAutoProbeStopped         atomic.Bool
	codexAutoProbeProxyCursor     atomic.Uint64
	codexTurnStateObservabilityMu sync.RWMutex
	codexTurnStateObservability   map[string]codexTurnStateObservation
	codexPrincipalUpstreamTotal   atomic.Uint64
	codexPrincipalLocalTotal      atomic.Uint64
	codexContextWindowMu          sync.Mutex
	codexContextWindowIDs         sync.Map // key: account ID, value: account-scoped UUID
}

// SetDistillationCounter wires the shared Redis-backed request counter used by
// distillation groups. It is intentionally a setter so existing test and
// embedding constructors remain source-compatible.
func (s *OpenAIGatewayService) SetDistillationCounter(source distillationCounter) {
	if s != nil {
		s.distillationCounterSource = source
	}
}

func (s *OpenAIGatewayService) IsDistillationGroupRequest(c *gin.Context, account *domain.Account) bool {
	return isDistillationGroupRequest(c, account)
}

func (s *OpenAIGatewayService) DistillationSessionID(ctx context.Context, c *gin.Context, account *domain.Account) (string, bool) {
	if s == nil {
		return "", false
	}
	return distillationSessionID(ctx, c, account, s.distillationCounterSource)
}

// NewOpenAIGatewayService creates a new OpenAIGatewayService
func NewOpenAIGatewayService(
	accountRepo ports.AccountRepository,
	usageLogRepo ports.UsageLogRepository,
	usageBillingRepo ports.UsageBillingRepository,
	userRepo ports.UserRepository,
	userSubRepo ports.UserSubscriptionRepository,
	userGroupRateRepo ports.UserGroupRateRepository,
	cache ports.GatewayCache,
	cfg *config.Config,
	schedulerSnapshot GatewaySchedulerSnapshotReader,
	concurrencyService GatewayConcurrency,
	billingService GatewayBillingEngine,
	rateLimitService GatewayRateLimitPolicy,
	billingCacheService ports.GatewayBillingCache,
	httpUpstream ports.HTTPUpstream,
	deferredService GatewayLastUsedScheduler,
	openAITokenProvider GatewayOpenAITokenProvider,
	grokTokenProvider GatewayGrokTokenProvider,
	resolver GatewayModelPricingResolver,
	channelService GatewayChannelReader,
	balanceNotifyService GatewayBalanceNotifier,
	settingService GatewaySettingsReader,
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository,
) *OpenAIGatewayService {
	schedulerSnapshot = nilcontract.Normalize[GatewaySchedulerSnapshotReader](schedulerSnapshot)
	concurrencyService = nilcontract.Normalize[GatewayConcurrency](concurrencyService)
	billingService = nilcontract.Normalize[GatewayBillingEngine](billingService)
	rateLimitService = nilcontract.Normalize[GatewayRateLimitPolicy](rateLimitService)
	billingCacheService = nilcontract.Normalize[ports.GatewayBillingCache](billingCacheService)
	settingService = nilcontract.Normalize[GatewaySettingsReader](settingService)
	channelService = nilcontract.Normalize[GatewayChannelReader](channelService)
	resolver = nilcontract.Normalize[GatewayModelPricingResolver](resolver)
	balanceNotifyService = nilcontract.Normalize[GatewayBalanceNotifier](balanceNotifyService)
	openAITokenProvider = nilcontract.Normalize[GatewayOpenAITokenProvider](openAITokenProvider)
	grokTokenProvider = nilcontract.Normalize[GatewayGrokTokenProvider](grokTokenProvider)
	deferredService = nilcontract.Normalize[GatewayLastUsedScheduler](deferredService)

	if cfg != nil {
		clientidentity.SetCodexIdentityEnforcementEnabled(!cfg.Gateway.DisableCodexIdentityEnforcement)
		openai.SetModelSpecificCodexInstructions(cfg.Gateway.CodexModelSpecificInstructions)
	}
	svc := &OpenAIGatewayService{
		accountRepo:         accountRepo,
		usageLogRepo:        usageLogRepo,
		usageBillingRepo:    usageBillingRepo,
		userRepo:            userRepo,
		userSubRepo:         userSubRepo,
		cache:               cache,
		cfg:                 cfg,
		codexDetector:       NewOpenAICodexClientRestrictionDetector(cfg),
		schedulerSnapshot:   nilcontract.Normalize[GatewaySchedulerSnapshotReader](schedulerSnapshot),
		concurrencyService:  nilcontract.Normalize[GatewayConcurrency](concurrencyService),
		billingService:      nilcontract.Normalize[GatewayBillingEngine](billingService),
		rateLimitService:    nilcontract.Normalize[GatewayRateLimitPolicy](rateLimitService),
		billingCacheService: nilcontract.Normalize[ports.GatewayBillingCache](billingCacheService),
		userGroupRateResolver: nilcontract.Normalize[GatewayUserGroupRateResolver](appbilling.NewUserGroupRateResolver(
			userGroupRateRepo,
			nil,
			ResolveUserGroupRateCacheTTL(cfg),
			nil,
			"service.openai_gateway",
		)),
		httpUpstream:            httpUpstream,
		deferredService:         nilcontract.Normalize(deferredService),
		openAITokenProvider:     nilcontract.Normalize[GatewayOpenAITokenProvider](openAITokenProvider),
		grokTokenProvider:       nilcontract.Normalize[GatewayGrokTokenProvider](grokTokenProvider),
		toolCorrector:           NewCodexToolCorrector(),
		openaiWSResolver:        nil,
		resolver:                nilcontract.Normalize[GatewayModelPricingResolver](resolver),
		channelService:          nilcontract.Normalize[GatewayChannelReader](channelService),
		balanceNotifyService:    nilcontract.Normalize[GatewayBalanceNotifier](balanceNotifyService),
		settingService:          nilcontract.Normalize[GatewaySettingsReader](settingService),
		userPlatformQuotaRepo:   userPlatformQuotaRepo,
		liveAttestation:         liveattestation.NewProvider(),
		liveAttestationCipher:   newLiveAttestationCipher(cfg),
		openAIIntegrityStates:   make(map[string]openAIIntegrityBinding),
		openAILocationCache:     make(map[string]openAILocationCacheEntry),
		responseHeaderFilter:    gatewayprotocol.CompileResponseHeaderFilter(cfg),
		codexSnapshotThrottle:   NewAccountWriteThrottle(appsettings.OpenAICodexSnapshotPersistMinInterval),
		openaiModelTransient:    newOpenAIAccountModelTransientState(openAIModelTransientDefaultMax),
		openaiStreamDegradation: newOpenAIStreamDegradationState(),
		sessionIDRateMetrics:    ops.DefaultOpenAISessionIDRateMetrics(),
	}
	svc.openaiWSResolver = openaiws.InternalNewOpenAIWSProtocolResolver(cfg, func() bool {
		return svc.isOpenAIWSModeRouterV2Enabled(context.Background())
	})
	if admissionCache, ok := cache.(ports.OpenAISessionIDAdmissionCache); ok {
		svc.sessionIDAdmissionCache = admissionCache
	}
	if rateLimitCache, ok := cache.(ports.OpenAIOAuthGatewayRateLimitCache); ok {
		svc.oauthGatewayRateLimitCache = rateLimitCache
	}
	if rateLimitService != nil {
		rateLimitService.SetAccountRuntimeBlocker(svc)
	}
	if openAITokenProvider != nil {
		openAITokenProvider.SetAccountRuntimeBlocker(svc)
	}
	svc.logOpenAIWSModeBootstrap()
	return svc
}

// ResolveCustomModelVideoAPIType resolves model-level video protocol routing.
// Accounts remain ordinary OpenAI-compatible accounts; this value only selects
// the endpoint adapter used for the current model.
func (s *OpenAIGatewayService) ResolveCustomModelVideoAPIType(ctx context.Context, model string) (string, bool, error) {
	if s == nil || s.customModelCapabilities == nil {
		return "", false, nil
	}
	return s.customModelCapabilities.ResolveVideoAPIType(ctx, model)
}

// ValidateCustomModelVideoRequest 按模型级媒体限制校验视频生成请求体。
func (s *OpenAIGatewayService) ValidateCustomModelVideoRequest(ctx context.Context, model string, body []byte) error {
	if s == nil || s.customModelCapabilities == nil {
		return nil
	}
	return s.customModelCapabilities.ValidateVideoRequest(ctx, model, body)
}

// ResolveChannelMapping 解析渠道级模型映射（代理到 ChannelService）
func (s *OpenAIGatewayService) ResolveChannelMapping(ctx context.Context, groupID int64, model string) appbilling.ChannelMappingResult {
	if s.channelService == nil {
		return appbilling.ChannelMappingResult{MappedModel: model}
	}
	return s.channelService.ResolveChannelMapping(ctx, groupID, model)
}

// IsModelRestricted 检查模型是否被渠道限制（代理到 ChannelService）
func (s *OpenAIGatewayService) IsModelRestricted(ctx context.Context, groupID int64, model string) bool {
	if s.channelService == nil {
		return false
	}
	return s.channelService.IsModelRestricted(ctx, groupID, model)
}

// ResolveChannelMappingAndRestrict 解析渠道映射。
// 模型限制检查已移至调度阶段，restricted 始终返回 false。
func (s *OpenAIGatewayService) ResolveChannelMappingAndRestrict(ctx context.Context, groupID *int64, model string) (appbilling.ChannelMappingResult, bool) {
	if s.channelService == nil {
		return appbilling.ChannelMappingResult{MappedModel: model}, false
	}
	return s.channelService.ResolveChannelMappingAndRestrict(ctx, groupID, model)
}

// isCodexImageGenerationBridgeEnabled 决定是否为 Codex 客户端自动注入 hosted
// image_generation 工具。该工具是 OpenAI Responses 专属能力，Kimi / DeepSeek /
// MiniMax 等经 OpenAI 网关转发的原生 Responses 上游不识别，注入后会被 400 拒绝，
// 因此非 OpenAI 平台账号一律不桥接，后续再按账号 → 渠道 → 全局的优先级取开关。
func (s *OpenAIGatewayService) isCodexImageGenerationBridgeEnabled(ctx context.Context, account *domain.Account, apiKey *domain.APIKey) bool {
	if account == nil || account.Platform != domain.PlatformOpenAI {
		return false
	}
	if override := account.CodexImageGenerationBridgeOverride(); override != nil {
		return *override
	}
	if s != nil && s.channelService != nil && apiKey != nil && apiKey.GroupID != nil {
		ch, err := s.channelService.GetChannelForGroup(ctx, *apiKey.GroupID)
		if err != nil {
			slog.Warn("failed to resolve codex image generation bridge channel override", "group_id", *apiKey.GroupID, "error", err)
		} else if override := ch.CodexImageGenerationBridgeOverride(domain.PlatformOpenAI); override != nil {
			return *override
		}
	}
	return s != nil && s.cfg != nil && s.cfg.Gateway.CodexImageGenerationBridgeEnabled
}

func (s *OpenAIGatewayService) IsUpstreamModelRestrictedByChannel(ctx context.Context, groupID int64, account *domain.Account, requestedModel string, requireCompact bool) bool {
	if s.channelService == nil {
		return false
	}
	if forwardModel, ok := scheduler.OpenAIForwardModelFromContext(ctx); ok {
		requestedModel = forwardModel.Model
		requireCompact = forwardModel.UseCompactModelMapping
	}
	upstreamModel := domain.ResolveOpenAIAccountUpstreamModelForRequest(account, requestedModel, requireCompact)
	if upstreamModel == "" {
		return false
	}
	return s.channelService.IsModelRestricted(ctx, groupID, upstreamModel)
}

func (s *OpenAIGatewayService) NeedsUpstreamChannelRestrictionCheck(ctx context.Context, groupID *int64) bool {
	if groupID == nil || s.channelService == nil {
		return false
	}
	ch, err := s.channelService.GetChannelForGroup(ctx, *groupID)
	if err != nil {
		slog.Warn("failed to check openai channel upstream restriction", "group_id", *groupID, "error", err)
		return false
	}
	if ch == nil || !ch.RestrictModels {
		return false
	}
	return ch.BillingModelSource == domain.BillingModelSourceUpstream
}

// ReplaceModelInBody 替换请求体中的 JSON model 字段（通用 gjson/sjson 实现）。
func (s *OpenAIGatewayService) ReplaceModelInBody(body []byte, newModel string) []byte {
	return approuting.ReplaceModelInBody(body, newModel)
}

func (s *OpenAIGatewayService) getCodexSnapshotThrottle() *accountWriteThrottle {
	if s != nil && s.codexSnapshotThrottle != nil {
		return s.codexSnapshotThrottle
	}
	return defaultOpenAICodexSnapshotPersistThrottle
}

func (s *OpenAIGatewayService) billingDeps() *appbilling.BillingDeps {
	return &appbilling.BillingDeps{
		AccountRepo:           s.accountRepo,
		UserRepo:              s.userRepo,
		UserSubRepo:           s.userSubRepo,
		BillingCacheService:   nilcontract.Normalize[appbilling.UsageBillingCache](s.billingCacheService),
		DeferredService:       nilcontract.Normalize[appbilling.UsageLastUsedScheduler](s.deferredService),
		BalanceNotifyService:  nilcontract.Normalize[appbilling.UsageBillingNotifier](s.balanceNotifyService),
		UserPlatformQuotaRepo: s.userPlatformQuotaRepo,
	}
}

// CloseOpenAIWSPool 关闭 OpenAI WebSocket 连接池的后台 worker 和空闲连接。
// 应在应用优雅关闭时调用。
func (s *OpenAIGatewayService) CloseOpenAIWSPool() {
	if s == nil {
		return
	}
	s.VideoStore().Stop()
	if s.liveBillingCancel != nil {
		s.liveBillingCancel()
	}
	if s.videoHoldSweepCancel != nil {
		s.videoHoldSweepCancel()
	}
	s.codexAutoProbeMu.Lock()
	s.codexAutoProbeStopped.Store(true)
	s.codexAutoProbeMu.Unlock()
	if s.codexAutoProbeCancel != nil {
		s.codexAutoProbeCancel()
		s.codexAutoProbeWG.Wait()
		s.codexAutoProbeWorkers.Wait()
	}
	if s.openaiWSPool != nil {
		s.openaiWSPool.Close()
	}
}

func (s *OpenAIGatewayService) InvalidateAgentIdentityWSConnections(accountID int64) {
	if pool := s.getOpenAIWSConnPool(); pool != nil {
		pool.ClearAccount(accountID)
	}
}

func (s *OpenAIGatewayService) logOpenAIWSModeBootstrap() {
	if s == nil || s.cfg == nil {
		return
	}
	wsCfg := s.cfg.Gateway.OpenAIWS
	openaiws.LogOpenAIWSModeInfo(
		"bootstrap enabled=%v oauth_enabled=%v apikey_enabled=%v force_http=%v responses_websockets_v2=%v responses_websockets=%v payload_log_sample_rate=%.3f event_flush_batch_size=%d event_flush_interval_ms=%d prewarm_cooldown_ms=%d retry_backoff_initial_ms=%d retry_backoff_max_ms=%d retry_jitter_ratio=%.3f retry_total_budget_ms=%d ws_read_limit_bytes=%d",
		wsCfg.Enabled,
		wsCfg.OAuthEnabled,
		wsCfg.APIKeyEnabled,
		wsCfg.ForceHTTP,
		wsCfg.ResponsesWebsocketsV2,
		wsCfg.ResponsesWebsockets,
		wsCfg.PayloadLogSampleRate,
		wsCfg.EventFlushBatchSize,
		wsCfg.EventFlushIntervalMS,
		wsCfg.PrewarmCooldownMS,
		wsCfg.RetryBackoffInitialMS,
		wsCfg.RetryBackoffMaxMS,
		wsCfg.RetryJitterRatio,
		wsCfg.RetryTotalBudgetMS,
		openaiws.ResolveOpenAIWSUpstreamMessageReadLimitBytes(s.cfg),
	)
}

func (s *OpenAIGatewayService) getCodexClientRestrictionDetector() CodexClientRestrictionDetector {
	if s != nil && s.codexDetector != nil {
		return s.codexDetector
	}
	var cfg *config.Config
	if s != nil {
		cfg = s.cfg
	}
	return NewOpenAICodexClientRestrictionDetector(cfg)
}

func (s *OpenAIGatewayService) getOpenAIWSProtocolResolver() openaiws.OpenAIWSProtocolResolver {
	if s != nil && s.openaiWSResolver != nil {
		return s.openaiWSResolver
	}
	var cfg *config.Config
	if s != nil {
		cfg = s.cfg
	}
	return openaiws.InternalNewOpenAIWSProtocolResolver(cfg, func() bool {
		return s != nil && s.isOpenAIWSModeRouterV2Enabled(context.Background())
	})
}

func (s *OpenAIGatewayService) isOpenAIWSModeRouterV2Enabled(ctx context.Context) bool {
	if s == nil {
		return false
	}
	if s.settingService != nil {
		return gatewaySettings(s.settingService).IsOpenAIWSModeRouterV2Enabled(ctx)
	}
	return s.cfg != nil && s.cfg.Gateway.OpenAIWS.ModeRouterV2Enabled
}

func classifyOpenAIWSReconnectReason(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	var fallbackErr *openaiws.OpenAIWSFallbackError
	if !errors.As(err, &fallbackErr) || fallbackErr == nil {
		return "", false
	}
	reason := strings.TrimSpace(fallbackErr.Reason)
	if reason == "" {
		return "", false
	}

	baseReason := strings.TrimPrefix(reason, "prewarm_")

	switch baseReason {
	case "policy_violation",
		"message_too_big",
		"upgrade_required",
		"ws_unsupported",
		"auth_failed",
		"invalid_encrypted_content",
		"previous_response_not_found":
		return reason, false
	}

	switch baseReason {
	case "read_event",
		"continuation_closed",
		"write_request",
		"write",
		"acquire_timeout",
		"acquire_conn",
		"conn_queue_full",
		"dial_failed",
		"upstream_5xx",
		"event_error",
		"error_event",
		"upstream_error_event",
		"ws_connection_limit_reached",
		"missing_final_response":
		return reason, true
	default:
		return reason, false
	}
}

// newOpenAIWSReconnectFailoverError converts a replay-safe WS failure into the
// common account-failover contract. WS reconnects are bounded inside Forward;
// once that budget is exhausted, returning the internal fallback wrapper would
// leave the HTTP handler with no account-switch signal and it could terminate
// the request without the normal local error sanitization.
func (s *OpenAIGatewayService) newOpenAIWSReconnectFailoverError(
	c *gin.Context,
	account *domain.Account,
	wsErr error,
) *domain.UpstreamFailoverError {
	cause := ""
	var fallbackErr *openaiws.OpenAIWSFallbackError
	if errors.As(wsErr, &fallbackErr) && fallbackErr != nil {
		if fallbackErr.Err != nil {
			cause = sanitizeStreamError(fallbackErr.Err)
		}
		if cause == "" {
			cause = strings.TrimSpace(fallbackErr.Reason)
		}
	}
	if cause == "" && wsErr != nil {
		cause = sanitizeStreamError(wsErr)
	}
	message := "OpenAI stream disconnected before completion"
	if cause != "" {
		message += ": " + cause
	}
	failoverErr := s.newOpenAIStreamFailoverError(
		c, account, false, "", nil, message,
	)
	// The WS loop already consumed its same-account reconnect budget. Let the
	// outer handler select a different account instead of replaying this one.
	failoverErr.RetryableOnSameAccount = false
	// A WS preamble/keepalive may have committed non-semantic bytes. Such bytes
	// are safe to replace with the next account's stream, but the handler's
	// one-switch guard only applies when a write actually happened.
	failoverErr.SafeToFailoverAfterWrite = c != nil && c.Writer != nil && c.Writer.Written()
	return failoverErr
}

// shouldFallbackOpenAIWSToHTTP reports handshake/protocol failures that are
// safe to replay through the HTTP Responses/SSE endpoint. It is intentionally
// limited to errors that occur before semantic output so a partially streamed
// response is never duplicated.
func shouldFallbackOpenAIWSToHTTP(err error) bool {
	if err == nil {
		return false
	}
	var fallbackErr *openaiws.OpenAIWSFallbackError
	if !errors.As(err, &fallbackErr) || fallbackErr == nil {
		return false
	}
	reason := strings.TrimPrefix(strings.TrimSpace(fallbackErr.Reason), "prewarm_")
	if reason == "auth_failed" {
		return openaiws.OpenAIWSDialAuthStatus(err) != 0
	}
	if reason != "upgrade_required" && reason != "ws_unsupported" {
		return false
	}
	var dialErr *openaiws.OpenAIWSDialError
	if errors.As(fallbackErr.Err, &dialErr) && dialErr != nil {
		return dialErr.StatusCode == http.StatusUpgradeRequired || dialErr.StatusCode == http.StatusBadRequest
	}
	// Upstream error events do not carry a dial status, but the classifier has
	// already established that the request was rejected for WS capability.
	return true
}

func classifyOpenAIWSDialHTTPFallback(err error) (string, bool) {
	if isOpenAIWSUpgradeRequiredDialError(err) {
		return "upgrade_required", true
	}
	if status := openaiws.OpenAIWSDialAuthStatus(err); status != 0 {
		return "auth_failed", true
	}
	return "", false
}

// A Codex prewarm account explicitly bridges HTTP ingress to upstream WSv2.
// Some otherwise valid OAuth accounts or their proxies reject that upgrade
// with 403 while the HTTP Responses endpoint remains available. Keep this
// compatibility predicate for callers that specifically distinguish prewarm.
func shouldFallbackCodexPrewarmWSForbiddenToHTTP(account *domain.Account, err error) bool {
	if account == nil || !account.IsCodexPrewarmContinuationEnabled() || err == nil {
		return false
	}
	var fallbackErr *openaiws.OpenAIWSFallbackError
	if !errors.As(err, &fallbackErr) || fallbackErr == nil {
		return false
	}
	reason := strings.TrimPrefix(strings.TrimSpace(fallbackErr.Reason), "prewarm_")
	if reason != "auth_failed" {
		return false
	}
	var dialErr *openaiws.OpenAIWSDialError
	return errors.As(fallbackErr.Err, &dialErr) && dialErr != nil && dialErr.StatusCode == http.StatusForbidden
}

func isOpenAIWSUpgradeRequiredDialError(err error) bool {
	if err == nil {
		return false
	}
	var dialErr *openaiws.OpenAIWSDialError
	return errors.As(err, &dialErr) && dialErr != nil && dialErr.StatusCode == http.StatusUpgradeRequired
}

func (s *OpenAIGatewayService) openAIWSRetryBackoff(attempt int) time.Duration {
	if attempt <= 0 {
		return 0
	}

	initial := appsettings.OpenAIWSRetryBackoffInitialDefault
	maxBackoff := appsettings.OpenAIWSRetryBackoffMaxDefault
	jitterRatio := appsettings.OpenAIWSRetryJitterRatioDefault
	if s != nil && s.cfg != nil {
		wsCfg := s.cfg.Gateway.OpenAIWS
		if wsCfg.RetryBackoffInitialMS > 0 {
			initial = time.Duration(wsCfg.RetryBackoffInitialMS) * time.Millisecond
		}
		if wsCfg.RetryBackoffMaxMS > 0 {
			maxBackoff = time.Duration(wsCfg.RetryBackoffMaxMS) * time.Millisecond
		}
		if wsCfg.RetryJitterRatio >= 0 {
			jitterRatio = wsCfg.RetryJitterRatio
		}
	}
	if initial <= 0 {
		return 0
	}
	if maxBackoff <= 0 {
		maxBackoff = initial
	}
	if maxBackoff < initial {
		maxBackoff = initial
	}
	if jitterRatio < 0 {
		jitterRatio = 0
	}
	if jitterRatio > 1 {
		jitterRatio = 1
	}

	shift := attempt - 1
	if shift < 0 {
		shift = 0
	}
	backoff := initial
	if shift > 0 {
		backoff = initial * time.Duration(1<<shift)
	}
	if backoff > maxBackoff {
		backoff = maxBackoff
	}
	if jitterRatio <= 0 {
		return backoff
	}
	jitter := time.Duration(float64(backoff) * jitterRatio)
	if jitter <= 0 {
		return backoff
	}
	delta := time.Duration(rand.Int63n(int64(jitter)*2+1)) - jitter
	withJitter := backoff + delta
	if withJitter < 0 {
		return 0
	}
	return withJitter
}

func (s *OpenAIGatewayService) openAIWSRetryTotalBudget() time.Duration {
	if s != nil && s.cfg != nil {
		ms := s.cfg.Gateway.OpenAIWS.RetryTotalBudgetMS
		if ms <= 0 {
			return 0
		}
		return time.Duration(ms) * time.Millisecond
	}
	return 0
}

func (s *OpenAIGatewayService) recordOpenAIWSRetryAttempt(backoff time.Duration) {
	if s == nil {
		return
	}
	s.openaiWSRetryMetrics.retryAttempts.Add(1)
	if backoff > 0 {
		s.openaiWSRetryMetrics.retryBackoffMs.Add(backoff.Milliseconds())
	}
}

func (s *OpenAIGatewayService) recordOpenAIWSRetryExhausted() {
	if s == nil {
		return
	}
	s.openaiWSRetryMetrics.retryExhausted.Add(1)
}

func (s *OpenAIGatewayService) recordOpenAIWSNonRetryableFastFallback() {
	if s == nil {
		return
	}
	s.openaiWSRetryMetrics.nonRetryableFastFallback.Add(1)
}

func (s *OpenAIGatewayService) SnapshotOpenAIWSRetryMetrics() domain.OpenAIWSRetryMetricsSnapshot {
	if s == nil {
		return domain.OpenAIWSRetryMetricsSnapshot{}
	}
	return domain.OpenAIWSRetryMetricsSnapshot{
		RetryAttemptsTotal:            s.openaiWSRetryMetrics.retryAttempts.Load(),
		RetryBackoffMsTotal:           s.openaiWSRetryMetrics.retryBackoffMs.Load(),
		RetryExhaustedTotal:           s.openaiWSRetryMetrics.retryExhausted.Load(),
		NonRetryableFastFallbackTotal: s.openaiWSRetryMetrics.nonRetryableFastFallback.Load(),
	}
}

func SnapshotOpenAICompatibilityFallbackMetrics() OpenAICompatibilityFallbackMetricsSnapshot {
	legacyReadFallbackTotal, legacyReadFallbackHit, legacyDualWriteTotal := openAIStickyCompatStats()
	isMaxTokensOneHaiku, thinkingEnabled, prefetchedStickyAccount, prefetchedStickyGroup, singleAccountRetry, accountSwitchCount := domain.RequestMetadataFallbackStats()

	readHitRate := float64(0)
	if legacyReadFallbackTotal > 0 {
		readHitRate = float64(legacyReadFallbackHit) / float64(legacyReadFallbackTotal)
	}
	metadataFallbackTotal := isMaxTokensOneHaiku + thinkingEnabled + prefetchedStickyAccount + prefetchedStickyGroup + singleAccountRetry + accountSwitchCount

	return OpenAICompatibilityFallbackMetricsSnapshot{
		SessionHashLegacyReadFallbackTotal: legacyReadFallbackTotal,
		SessionHashLegacyReadFallbackHit:   legacyReadFallbackHit,
		SessionHashLegacyDualWriteTotal:    legacyDualWriteTotal,
		SessionHashLegacyReadHitRate:       readHitRate,

		MetadataLegacyFallbackIsMaxTokensOneHaikuTotal: isMaxTokensOneHaiku,
		MetadataLegacyFallbackThinkingEnabledTotal:     thinkingEnabled,
		MetadataLegacyFallbackPrefetchedStickyAccount:  prefetchedStickyAccount,
		MetadataLegacyFallbackPrefetchedStickyGroup:    prefetchedStickyGroup,
		MetadataLegacyFallbackSingleAccountRetryTotal:  singleAccountRetry,
		MetadataLegacyFallbackAccountSwitchCountTotal:  accountSwitchCount,
		MetadataLegacyFallbackTotal:                    metadataFallbackTotal,
	}
}

func (s *OpenAIGatewayService) detectCodexClientRestriction(c *gin.Context, account *domain.Account, body []byte) CodexClientRestrictionDetectionResult {
	// 安全默认：即便缺 settingService（仅测试/误配可达）也保持指纹门为默认种子，
	// 避免零值 policy（nil 信号）让指纹门失败开放。有 settingService 时整体覆盖为全局策略。
	policy := appsettings.CodexRestrictionPolicy{EngineFingerprintSignals: openai.DefaultEngineFingerprintSignals}
	if account != nil && account.IsCodexCLIOnlyEnabled() && s != nil && s.settingService != nil {
		ctx := context.Background()
		if c != nil && c.Request != nil {
			ctx = c.Request.Context()
		}
		policy = gatewaySettings(s.settingService).GetCodexRestrictionPolicy(ctx)
	}
	return s.getCodexClientRestrictionDetector().Detect(c, account, policy, body)
}

// isolateOpenAISessionID 将 apiKeyID 混入 session 标识符，
// 确保不同 API Key 的用户即使使用相同的原始 session_id/conversation_id，
// 到达上游的标识符也不同，防止跨用户会话碰撞。
func isolateOpenAISessionID(apiKeyID int64, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	h := xxhash.New()
	_, _ = fmt.Fprintf(h, "k%d:", apiKeyID)
	_, _ = h.WriteString(raw)
	return fmt.Sprintf("%016x", h.Sum64())
}

func logCodexCLIOnlyDetection(ctx context.Context, c *gin.Context, account *domain.Account, apiKeyID int64, result CodexClientRestrictionDetectionResult, body []byte) {
	if !result.Enabled {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	accountID := int64(0)
	if account != nil {
		accountID = account.ID
	}
	fields := []zap.Field{
		zap.String("component", "service.openai_gateway"),
		zap.Int64("account_id", accountID),
		zap.Bool("codex_cli_only_enabled", result.Enabled),
		zap.Bool("codex_official_client_match", result.Matched),
		zap.String("reject_reason", result.Reason),
	}
	if apiKeyID > 0 {
		fields = append(fields, zap.Int64("api_key_id", apiKeyID))
	}
	if !result.Matched {
		fields = appendCodexCLIOnlyRejectedRequestFields(fields, c, body)
	}
	log := logger.FromContext(ctx).With(fields...)
	if result.Matched {
		log.Info("OpenAI codex_cli_only 放行请求")
		return
	}
	log.Warn("OpenAI codex_cli_only 拒绝非官方客户端请求")
}

func appendCodexCLIOnlyRejectedRequestFields(fields []zap.Field, c *gin.Context, body []byte) []zap.Field {
	if c == nil || c.Request == nil {
		return fields
	}

	req := c.Request
	requestModel, requestStream, promptCacheKey := extractOpenAIRequestMetaFromBody(body)
	fields = append(fields,
		zap.String("request_method", strings.TrimSpace(req.Method)),
		zap.String("request_path", strings.TrimSpace(req.URL.Path)),
		zap.String("request_query", strings.TrimSpace(req.URL.RawQuery)),
		zap.String("request_host", strings.TrimSpace(req.Host)),
		zap.String("request_client_ip", strings.TrimSpace(ip.GetClientIP(c))),
		zap.String("request_remote_addr", strings.TrimSpace(req.RemoteAddr)),
		zap.String("request_user_agent", strings.TrimSpace(req.Header.Get("User-Agent"))),
		zap.String("request_content_type", strings.TrimSpace(req.Header.Get("Content-Type"))),
		zap.Int64("request_content_length", req.ContentLength),
		zap.Bool("request_stream", requestStream),
	)
	if requestModel != "" {
		fields = append(fields, zap.String("request_model", requestModel))
	}
	if promptCacheKey != "" {
		fields = append(fields, zap.String("request_prompt_cache_key_sha256", hashSensitiveValueForLog(promptCacheKey)))
	}

	if headers := snapshotCodexCLIOnlyHeaders(req.Header); len(headers) > 0 {
		fields = append(fields, zap.Any("request_headers", headers))
	}
	fields = append(fields, zap.Int("request_body_size", len(body)))
	return fields
}

func snapshotCodexCLIOnlyHeaders(header http.Header) map[string]string {
	if len(header) == 0 {
		return nil
	}
	result := make(map[string]string, len(codexCLIOnlyDebugHeaderWhitelist))
	for _, key := range codexCLIOnlyDebugHeaderWhitelist {
		value := strings.TrimSpace(header.Get(key))
		if value == "" {
			continue
		}
		result[strings.ToLower(key)] = ops.TruncateString(value, appsettings.CodexCLIOnlyHeaderValueMaxBytes)
	}
	return result
}

func hashSensitiveValueForLog(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

// GetAccessToken gets the access token for an OpenAI account
func (s *OpenAIGatewayService) GetAccessToken(ctx context.Context, account *domain.Account) (string, string, error) {
	if account != nil && account.IsOpenAIOAuth() {
		if err := checkOpenAIDispatch(ctx); err != nil {
			return "", "", err
		}
	}
	if account.IsShadow() {
		credAccount, err := gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account)
		if account.IsOpenAIOAuth() {
			if stopped := checkOpenAIDispatch(ctx); stopped != nil {
				return "", "", stopped
			}
		}
		if err != nil {
			return "", "", err
		}
		account = credAccount
	}
	switch account.Type {
	case domain.AccountTypeOAuth:
		if account.IsOpenAIAgentIdentity() {
			return "", domain.OpenAIAuthModeAgentIdentity, nil
		}
		if account.Platform == domain.PlatformGrok {
			if s.grokTokenProvider != nil {
				accessToken, err := s.grokTokenProvider.GetAccessToken(ctx, account)
				if err != nil {
					return "", "", err
				}
				return accessToken, "oauth", nil
			}
			accessToken := account.GetGrokAccessToken()
			if accessToken == "" {
				return "", "", errors.New("access_token not found in credentials")
			}
			return accessToken, "oauth", nil
		}
		// 使用 TokenProvider 获取缓存的 token
		if s.openAITokenProvider != nil {
			accessToken, err := s.openAITokenProvider.GetAccessToken(ctx, account)
			if stopped := checkOpenAIDispatch(ctx); stopped != nil {
				return "", "", stopped
			}
			if err != nil {
				if failure := openAIRefreshFailure(err); failure != nil {
					return "", "", failure
				}
				return "", "", err
			}
			return accessToken, "oauth", nil
		}
		// 降级：TokenProvider 未配置时直接从账号读取
		accessToken := account.GetOpenAIAccessToken()
		if accessToken == "" {
			return "", "", errors.New("access_token not found in credentials")
		}
		return accessToken, "oauth", nil
	case domain.AccountTypeAPIKey:
		if account.Platform == domain.PlatformGrok {
			apiKey := strings.TrimSpace(account.GetCredential("api_key"))
			if apiKey == "" {
				return "", "", errors.New("api_key not found in credentials")
			}
			return apiKey, "apikey", nil
		}
		apiKey := account.GetOpenAIProtocolAPIKey()
		if apiKey == "" {
			return "", "", errors.New("api_key not found in credentials")
		}
		return apiKey, "apikey", nil
	default:
		return "", "", fmt.Errorf("unsupported account type: %s", account.Type)
	}
}

type GatewayUsageActivityNotifier interface{ NotifyAccountUsed(*domain.Account) }

// RuntimeSettingsAvailable reports the presence used by optional transport policy.
func (s *OpenAIGatewayService) RuntimeSettingsAvailable() bool {
	return s != nil && s.settingService != nil
}

// SetOpenAIQuotaLimitChecker binds quota recovery to the existing rate policy.
func (s *OpenAIGatewayService) SetOpenAIQuotaLimitChecker(checker ports.OpenAIQuotaLimitChecker) {
	if s != nil && s.rateLimitService != nil {
		gatewayOptionalRateLimitService(s.rateLimitService).SetOpenAIQuotaLimitChecker(checker)
	}
}

func (s *OpenAIGatewayService) SetOpenAIUsageActivityNotifier(notifier GatewayUsageActivityNotifier) {
	if s != nil {
		s.usageSync = nilcontract.Normalize(notifier)
	}
}

// SetRuntimeDependencies completes startup-only routing and probe bindings.
func (s *OpenAIGatewayService) SetRuntimeDependencies(capabilities ports.CustomModelCapabilityResolver, proxyRepo ports.ProxyRepository, probeLock leaderlock.LeaderLockCache) {
	s.customModelCapabilities = capabilities
	s.proxyRepo = proxyRepo
	s.codexAutoProbeLock = probeLock
	s.enableOpenAIWorkspaceRouting()
}

// LegacyImagesEnabled delegates the existing nil-safe settings behavior.
func (s *OpenAIGatewayService) LegacyImagesEnabled(ctx context.Context) bool {
	return gatewaySettings(s.settingService).OpenAIImagesLegacyEnabled(ctx)
}

func (s *OpenAIGatewayService) DefaultRateMultiplier() float64 {
	if s.cfg != nil {
		return s.cfg.Default.RateMultiplier
	}
	return 1
}
