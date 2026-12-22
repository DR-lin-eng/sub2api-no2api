package gateway

import (
	"context"
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

// GatewayLastUsedScheduler records activity without owning the background queue.
type GatewayLastUsedScheduler interface{ ScheduleLastUsedUpdate(int64) }

type GatewaySchedulerSnapshotReader interface {
	CachedAccountSchedulingState(context.Context, int64) (scheduler.AccountSchedulingState, bool, error)
	GetAccount(ctx context.Context, accountID int64) (*domain.Account, error)
	GetGroupByIDLite(ctx context.Context, groupID int64) (*domain.Group, error)
	ListSchedulableAccounts(ctx context.Context, groupID *int64, platform string, hasForcePlatform bool) ([]domain.Account, bool, error)
}

type GatewayConcurrency interface {
	scheduler.LiveConcurrencyCache
	AcquireAccountSlot(ctx context.Context, accountID int64, maxConcurrency int) (*scheduler.AcquireResult, error)
	AcquireAccountSlotForTier(ctx context.Context, accountID int64, maxConcurrency int, tier domain.RequestSchedulingTier) (*scheduler.AcquireResult, error)
	ApplyCPAPoolCapacity(ctx context.Context, account *domain.Account) (*domain.Account, bool)
	ApplyCPAPoolCapacityBatch(ctx context.Context, accounts []domain.Account) []domain.Account
	ApplyRequestPriorityAdmissionSettings(settings appsettings.RequestPriorityAdmissionSettings)
	GetAccountWaitingCount(ctx context.Context, accountID int64) (int, error)
	GetAccountsLoadBatch(context.Context, []domain.AccountWithConcurrency) (map[int64]*domain.AccountLoadInfo, error)
	GetAccountsLoadBatchFresh(ctx context.Context, accounts []domain.AccountWithConcurrency) (map[int64]*domain.AccountLoadInfo, error)
	GetUsersLoadBatch(context.Context, []domain.UserWithConcurrency) (map[int64]*domain.UserLoadInfo, error)
	PriorityAdmissionEnabledForRequest(ctx context.Context) bool
	SupportsLiveConcurrency() bool
}

type GatewayBillingEngine interface {
	SeedanceVideoPricing(model, resolution string, hasVideoInput bool) (*domain.ModelPricing, string)
	HasIdentifiedTokenPricing(string) bool
	CalculateCostInternalWithPolicy(model string, tokens domain.UsageTokens, rateMultiplier float64, imageRateMultiplier *float64, serviceTier string, channelPricing *domain.ChannelModelPricing, longContextBillingEnabled bool) (*appbilling.CostBreakdown, error)
	CalculateCostUnified(input appbilling.CostInput) (*appbilling.CostBreakdown, error)
	CalculateCostWithLongContext(model string, tokens domain.UsageTokens, rateMultiplier float64, threshold int, extraMultiplier float64) (*appbilling.CostBreakdown, error)
	CalculateCostWithServiceTier(model string, tokens domain.UsageTokens, rateMultiplier float64, serviceTier string) (*appbilling.CostBreakdown, error)
	CalculateImageCost(model string, imageSize string, imageCount int, groupConfig *appbilling.ImagePriceConfig, rateMultiplier float64) *appbilling.CostBreakdown
	CalculateSearchCost(numCalls int, groupPricePer1k *float64, rateMultiplier float64) *appbilling.CostBreakdown
	CalculateVideoCost(model string, resolution string, videoCount int, durationSeconds int, groupConfig *appbilling.VideoPriceConfig, rateMultiplier float64) (*appbilling.CostBreakdown, error)
	CalculateWebSearchCost(callCount int, groupPrice *float64, rateMultiplier float64) *appbilling.CostBreakdown
	GetModelPricing(model string) (*domain.ModelPricing, error)
}

type GatewayRateLimitPolicy interface {
	CalculateOpenAI429ResetTime(headers http.Header) *time.Time
	CheckErrorPolicy(ctx context.Context, account *domain.Account, statusCode int, responseBody []byte, requestedModel ...string) domain.ErrorPolicyResult
	Get429FallbackCooldown(ctx context.Context, account *domain.Account) (time.Duration, bool)
	HandleOpenAIImageRateLimit(ctx context.Context, account *domain.Account, statusCode int, headers http.Header, responseBody []byte) bool
	HandleStreamTimeout(ctx context.Context, account *domain.Account, model string) bool
	HandleTempUnschedulable(ctx context.Context, account *domain.Account, statusCode int, responseBody []byte, requestedModel ...string) bool
	HandleUpstreamError(ctx context.Context, account *domain.Account, statusCode int, headers http.Header, responseBody []byte, requestedModel ...string) (shouldDisable bool)
	HandleUpstreamInsufficientBalance(ctx context.Context, account *domain.Account, statusCode int, responseBody []byte) bool
	HandleUpstreamModelNotFound(ctx context.Context, account *domain.Account, requestedModel string, statusCode int, responseBody []byte) bool
	HasAccountRepository() bool
	MaybeAutoDisableOpenAIAccountOnFailure(ctx context.Context, account *domain.Account, statusCode int, headers http.Header, responseBody []byte) bool
	MaybeHandleOpenAITeamLinkedError(ctx context.Context, account *domain.Account, statusCode int, responseBody []byte)
	PersistOpenAI429PlanType(ctx context.Context, account *domain.Account, responseBody []byte)
	PersistOpenAICodexSnapshot(ctx context.Context, account *domain.Account, headers http.Header)
	ResetOpenAI403Counter(ctx context.Context, accountID int64)
	ResetOpenAIFailureCounterAfterSuccess(ctx context.Context, accountID int64)
	SetAccountRuntimeBlocker(blocker scheduler.AccountRuntimeBlocker)
	SetOpenAIQuotaLimitChecker(checker ports.OpenAIQuotaLimitChecker)
	SettingRepository() ports.SettingRepository
	TryAutoDeleteOAuthAccountOnAuthError(ctx context.Context, account *domain.Account, statusCode int, responseBody []byte) bool
	TryTempUnschedulable(ctx context.Context, account *domain.Account, statusCode int, responseBody []byte, requestedModel ...string) bool
	UpdateSessionWindow(ctx context.Context, account *domain.Account, headers http.Header)
}

type GatewayAccountIdentity interface {
	ApplyFingerprint(req *http.Request, fp *domain.Fingerprint)
	GetOrCreateFingerprint(ctx context.Context, accountID int64, headers http.Header) (*domain.Fingerprint, error)
	RewriteUserIDWithMasking(ctx context.Context, body []byte, account *domain.Account, accountUUID string, cachedClientID string, fingerprintUA string) ([]byte, error)
	RewriteUserIDWithSessionID(body []byte, account *domain.Account, accountUUID string, cachedClientID string, fingerprintUA string, sessionID string) ([]byte, error)
}

type GatewayClaudeTokenProvider interface {
	GetAccessToken(ctx context.Context, account *domain.Account) (string, error)
}

type GatewaySettingsReader interface {
	IsWebSearchEmulationEnabled(context.Context) bool
	ImageIndependentSchedulingEnabled(context.Context) bool
	CodexSimulationSettingsSnapshot(_ context.Context) appsettings.CodexSimulationSettings
	GetBetaPolicyRuntimeSettings(ctx context.Context) (*appsettings.BetaPolicySettings, error)
	GetClaudeOAuthSystemPromptInjectionSettings(ctx context.Context) (enabled bool, prompt string, blocks string)
	GetCodexRestrictionPolicy(ctx context.Context) appsettings.CodexRestrictionPolicy
	GetCyberSessionBlockRuntime(ctx context.Context) (bool, time.Duration)
	GetGatewayForwardingSettings(ctx context.Context) (fingerprintUnification bool, metadataPassthrough bool, cchSigning bool)
	GetOpenAIFastPolicySettings(ctx context.Context) (*appsettings.OpenAIFastPolicySettings, error)
	GetOpenAIImagesOAuthUnavailableCooldownSettings(ctx context.Context) (*appsettings.OpenAIImagesOAuthUnavailableCooldownSettings, error)
	GetOpenAILocationSettings(ctx context.Context) (bool, float64, float64)
	GetOpenAIOAuthForceRelaySettings(ctx context.Context) (bool, string, error)
	GetOpenAIQuotaAutoPauseSettings(ctx context.Context) appsettings.OpsOpenAIAccountQuotaAutoPauseSettings
	GetOpenAIRequestTimezoneSettings(ctx context.Context) (bool, string)
	GetRectifierSettings(ctx context.Context) (*appsettings.RectifierSettings, error)
	GetStreamResponseHeaderTimeoutSeconds() int
	GetThinkingDisplayMode(ctx context.Context) string
	IsAnthropicCacheTTL1hInjectionEnabled(ctx context.Context) bool
	IsBudgetRectifierEnabled(ctx context.Context) bool
	IsClientDatelineNormalizationEnabled(ctx context.Context) bool
	IsCyberPolicyUserAllowlisted(ctx context.Context, userID int64) bool
	IsGlobalTempUnschedulableEnabled(context.Context) bool
	IsOpenAIVisibleOutputTTFTEnabled(ctx context.Context) bool
	IsOpenAIWSModeRouterV2Enabled(ctx context.Context) bool
	IsRewriteMessageCacheControlEnabled(ctx context.Context) bool
	IsSignatureRectifierEnabled(ctx context.Context) bool
	IsStreamModePerformanceEnabled(ctx context.Context) bool
	IsStreamResponseHeaderTimeoutDegradationEnabled() bool
	OpenAIImagesLegacyEnabled(ctx context.Context) bool
	OpenAILenovoAttributionEnabled(ctx context.Context) bool
	OpenAIOAuthAttestationEnabled(ctx context.Context) bool
	OpenAIStreamRuntimeSettings(ctx context.Context) appsettings.OpenAIStreamRuntimeSettings
	RuntimeConfig() *config.Config
}

type GatewayTLSProfileResolver interface {
	ResolveTLSProfile(account *domain.Account) *tlsfingerprint.Profile
	SetCodexSimulationSettingService(settingService accounttransport.TLSRuntimeSettingsReader)
}

type GatewayChannelReader interface {
	GetChannelForGroup(context.Context, int64) (*domain.Channel, error)
	GetChannelModelPricing(ctx context.Context, groupID int64, model string) *domain.ChannelModelPricing
	GetGroupByIDLite(ctx context.Context, id int64) (*domain.Group, error)
	GetGroupPlatform(context.Context, int64) string
	IsModelRestricted(ctx context.Context, groupID int64, model string) bool
	ResolveChannelMapping(ctx context.Context, groupID int64, model string) appbilling.ChannelMappingResult
	ResolveChannelMappingAndRestrict(ctx context.Context, groupID *int64, model string) (appbilling.ChannelMappingResult, bool)
}

type GatewayModelPricingResolver interface {
	appbilling.CostPricingResolver
	ChannelPricingReader() appbilling.ChannelModelPricingReader
	Resolve(ctx context.Context, input domain.PricingInput) *domain.ResolvedPricing
}

type GatewayCompositeRouteResolver interface {
	ListExactPublicModels(ctx context.Context, groupID int64, endpoint string, includeSystemOne bool) ([]string, error)
	Resolve(ctx context.Context, groupID int64, model string, endpoint string) (approuting.CompositeRouteDecision, error)
}

type GatewayBalanceNotifier interface {
	CheckAccountQuotaAfterIncrement(context.Context, *domain.Account, float64, *domain.AccountQuotaState)
	CheckBalanceAfterDeduction(context.Context, *domain.User, float64, float64)
	SubmitUsageNotifications(*appbilling.PostUsageBillingParams, *appbilling.BillingDeps, *domain.UsageBillingApplyResult)
}

type GatewayDigestSessions interface {
	Find(groupID int64, prefixHash string, digestChain string) (uuid string, accountID int64, matchedChain string, found bool)
	Save(groupID int64, prefixHash string, digestChain string, uuid string, accountID int64, oldDigestChain string)
}

type GatewayUserGroupRateResolver interface {
	Resolve(ctx context.Context, userID int64, groupID int64, groupDefaultMultiplier float64) float64
}

type GatewayOpenAITokenProvider interface {
	CodexPersonalAccessTokenCredentials(ctx context.Context, account *domain.Account, token string, proxyURL string) (map[string]any, error)
	GetAccessToken(ctx context.Context, account *domain.Account) (string, error)
	RefreshAfterUnauthorized(ctx context.Context, account *domain.Account) error
	SetAccountRuntimeBlocker(blocker scheduler.AccountRuntimeBlocker)
}

type GatewayGrokTokenProvider interface {
	GetAccessToken(ctx context.Context, account *domain.Account) (string, error)
	InvalidateToken(ctx context.Context, account *domain.Account) error
}
