package service

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// Compatibility names retain the pre-migration application API.
type AccountRepository = ports.AccountRepository

type ClusterTaskCoordinator = ports.ClusterTaskCoordinator

type GroupRepository = ports.GroupRepository

type HTTPUpstream = ports.HTTPUpstream

type ProxyRepository = ports.ProxyRepository

type RoutedHTTPUpstream = ports.RoutedHTTPUpstream

type SecretEncryptor = ports.SecretEncryptor

type SettingRepository = ports.SettingRepository

type UserRepository = ports.UserRepository

type VirtualClientRoutedHTTPUpstream = ports.VirtualClientRoutedHTTPUpstream

type APIKeyAuthCacheInvalidator = ports.APIKeyAuthCacheInvalidator

type BatchImageRepository = ports.BatchImageRepository

type GeminiTokenCache = ports.GeminiTokenCache

type UsageBillingRepository = ports.UsageBillingRepository

type UsageLogRepository = ports.UsageLogRepository

type UserGroupRateRepository = ports.UserGroupRateRepository

type ContentModerationHashCache = ports.ContentModerationHashCache

type ContentModerationRepository = ports.ContentModerationRepository

type NotificationEmailSender = ports.NotificationEmailSender

type IdempotencyRepository = ports.IdempotencyRepository

type OwnedUserSubscriptionRepository = ports.OwnedUserSubscriptionRepository

type UserSubscriptionRepository = ports.UserSubscriptionRepository

type EmailCache = ports.EmailCache

type AffiliateRepository = ports.AffiliateRepository

type RedeemCache = ports.RedeemCache

type RedeemCodeRepository = ports.RedeemCodeRepository

type RedeemCodeUsageValueWriter = ports.RedeemCodeUsageValueWriter

type RedeemUserAdjustmentRepository = ports.RedeemUserAdjustmentRepository

type BillingCache = ports.BillingCache

type BillingInflightReservationCache = ports.BillingInflightReservationCache

type BillingMutationVersionCache = ports.BillingMutationVersionCache

type BillingPendingAPIKeyUsageReader = ports.BillingPendingAPIKeyUsageReader

type BillingPendingUsageReader = ports.BillingPendingUsageReader

type UsageBillingQueueAdmin = ports.UsageBillingQueueAdmin

type UsageBillingQueueLoadSink = ports.UsageBillingQueueLoadSink

type UsageBillingQueueLoadSource = ports.UsageBillingQueueLoadSource

type UsageBillingRequestLoadSource = ports.UsageBillingRequestLoadSource

type UsageBillingWorkerLoadSource = ports.UsageBillingWorkerLoadSource

type UsageCleanupRepository = ports.UsageCleanupRepository

type UserPlatformQuotaRepository = ports.UserPlatformQuotaRepository

type UserRPMCache = ports.UserRPMCache

type VideoBalanceHoldRepository = ports.VideoBalanceHoldRepository

type APIKeyConcurrencyCache = ports.APIKeyConcurrencyCache

type ErrorPassthroughCache = ports.ErrorPassthroughCache

type ErrorPassthroughRepository = ports.ErrorPassthroughRepository

type OpenAIWSIngressLeaseCache = ports.OpenAIWSIngressLeaseCache

type OpsIngressRejectRepository = ports.OpsIngressRejectRepository

type OpsRepository = ports.OpsRepository

type PriorityAdmissionCache = ports.PriorityAdmissionCache

type APIKeyAuthBloomCache = ports.APIKeyAuthBloomCache

type APIKeyAuthBloomRepository = ports.APIKeyAuthBloomRepository

type APIKeyCache = ports.APIKeyCache

type APIKeyLastUsedScheduler = ports.APIKeyLastUsedScheduler

type APIKeyRepository = ports.APIKeyRepository

type AliyunCaptchaVerifier = ports.AliyunCaptchaVerifier

type AuthCacheInvalidationOutboxRepository = ports.AuthCacheInvalidationOutboxRepository

type CapVerifier = ports.CapVerifier

type InvalidAuthEdgeBlocker = ports.InvalidAuthEdgeBlocker

type MCPOAuthRepository = ports.MCPOAuthRepository

type OAuth2ProviderStore = ports.OAuth2ProviderStore

type PasskeyRepository = ports.PasskeyRepository

type PasskeySessionStore = ports.PasskeySessionStore

type PromoCodeRepository = ports.PromoCodeRepository

type RateLimitCacheInvalidator = ports.RateLimitCacheInvalidator

type RecaptchaVerifier = ports.RecaptchaVerifier

type RefreshTokenCache = ports.RefreshTokenCache

type TencentCaptchaVerifier = ports.TencentCaptchaVerifier

type TotpCache = ports.TotpCache

type TotpEmailVerifier = ports.TotpEmailVerifier

type TurnstileVerifier = ports.TurnstileVerifier

type AccountRuntimeStateCleaner = ports.AccountRuntimeStateCleaner

type GeminiCachedContent = ports.GeminiCachedContent

type GeminiCachedContentRepository = ports.GeminiCachedContentRepository

type GrokCredentialMutationSnapshot = ports.GrokCredentialMutationSnapshot

type GrokOAuthClient = ports.GrokOAuthClient

type GrokOAuthConditionalErrorRepository = ports.GrokOAuthConditionalErrorRepository

type GrokOAuthTokenService = ports.GrokOAuthTokenService

type GrokTokenInfo = ports.GrokTokenInfo

type Internal500CounterCache = ports.Internal500CounterCache

type OAuthRefreshExecutor = ports.OAuthRefreshExecutor

type OpenAI403CounterCache = ports.OpenAI403CounterCache

type OpenAIFailureCounterCache = ports.OpenAIFailureCounterCache

type OpenAIQuotaLimitChecker = ports.OpenAIQuotaLimitChecker

type StickySessionCompareAndDeleteCache = ports.StickySessionCompareAndDeleteCache

type TempUnschedCache = ports.TempUnschedCache

type TimeoutCounterCache = ports.TimeoutCounterCache

type TokenCacheInvalidator = ports.TokenCacheInvalidator

type TokenRefresher = ports.TokenRefresher

type OpenAIWSStateStore = ports.OpenAIWSStateStore

type SchedulerCache = ports.SchedulerCache

type SchedulerOutboxCleanupLease = ports.SchedulerOutboxCleanupLease

type SchedulerOutboxRepository = ports.SchedulerOutboxRepository

type SchedulerV2Cache = ports.SchedulerV2Cache

type ChannelCachePubSub = ports.ChannelCachePubSub

type ChannelRepository = ports.ChannelRepository

type ClaudeOAuthClient = ports.ClaudeOAuthClient

type ClaudeTokenCache = ports.ClaudeTokenCache

type CompositeModelRouteRepository = ports.CompositeModelRouteRepository

type GrokOAuthRefreshMutationRepository = ports.GrokOAuthRefreshMutationRepository

type GrokOAuthRefreshSuccessRepository = ports.GrokOAuthRefreshSuccessRepository

type IdentityCache = ports.IdentityCache

type OAuthModelSyncAccountRepository = ports.OAuthModelSyncAccountRepository

type OpenAIOAuthClient = ports.OpenAIOAuthClient

type OpenAIOAuthRefreshSuccessRepository = ports.OpenAIOAuthRefreshSuccessRepository

type OpenAISIWCOAuthClient = ports.OpenAISIWCOAuthClient

type OpenAITokenCache = ports.OpenAITokenCache

type TLSFingerprintProfileCache = ports.TLSFingerprintProfileCache

type TLSFingerprintProfileRepository = ports.TLSFingerprintProfileRepository

type CustomModelCapabilityResolver = ports.CustomModelCapabilityResolver

type CustomModelConfigRepository = ports.CustomModelConfigRepository

type GatewayBillingCache = ports.GatewayBillingCache

type OpenAICodexSessionCache = ports.OpenAICodexSessionCache

type OpenAIIntegrityStateCache = ports.OpenAIIntegrityStateCache

type OpenAILenovoAttributionRepository = ports.OpenAILenovoAttributionRepository

type OpenAILocationCache = ports.OpenAILocationCache

type OpenAILocationOffsetRepository = ports.OpenAILocationOffsetRepository

type OpenAIOAuthGatewayRateLimitCache = ports.OpenAIOAuthGatewayRateLimitCache

type OpenAISessionIDAdmissionCache = ports.OpenAISessionIDAdmissionCache

type OpenAIWSAtomicGenerationCache = ports.OpenAIWSAtomicGenerationCache

type SessionLimitLeaseCache = ports.SessionLimitLeaseCache

type StickySessionCASCache = ports.StickySessionCASCache

type ClusterReleaseRepository = ports.ClusterReleaseRepository

type ClusterRepository = ports.ClusterRepository

type GitHubReleaseClient = ports.GitHubReleaseClient

type UpdateCache = ports.UpdateCache

type AdminGroupRepository = ports.AdminGroupRepository

type GroupDuplicateRepository = ports.GroupDuplicateRepository

type GroupUsageRollupRepository = ports.GroupUsageRollupRepository

type ProxyAutoAssignmentRepository = ports.ProxyAutoAssignmentRepository

type ProxyExitInfoProber = ports.ProxyExitInfoProber

type ProxyHealthRepository = ports.ProxyHealthRepository

type ProxyLatencyCache = ports.ProxyLatencyCache

type AccountBillingSettingsRepository = ports.AccountBillingSettingsRepository

type AccountDuplicateRepository = ports.AccountDuplicateRepository

type AccountQualityArtifactRepository = ports.AccountQualityArtifactRepository

type AccountStatusSummaryRepository = ports.AccountStatusSummaryRepository

type AdminAccountFeatureListService = ports.AdminAccountFeatureListService

type AdminAccountFeatureSchedulerFilterService = ports.AdminAccountFeatureSchedulerFilterService

type AdminAccountOAuthPlanListService = ports.AdminAccountOAuthPlanListService

type AdminAccountOAuthPlanSchedulerFilterService = ports.AdminAccountOAuthPlanSchedulerFilterService

type AdminAccountOAuthQuotaListService = ports.AdminAccountOAuthQuotaListService

type AdminAccountOAuthQuotaSchedulerFilterService = ports.AdminAccountOAuthQuotaSchedulerFilterService

type AdminAccountRepository = ports.AdminAccountRepository

type AdminAccountStatusSummaryService = ports.AdminAccountStatusSummaryService

type ScheduledTestPlanRepository = ports.ScheduledTestPlanRepository

type ScheduledTestResultRepository = ports.ScheduledTestResultRepository

type UserEmailBlacklistRepository = ports.UserEmailBlacklistRepository

type AnnouncementReadRepository = ports.AnnouncementReadRepository

type AnnouncementRepository = ports.AnnouncementRepository

type AuditLogRepository = ports.AuditLogRepository

type CloudflareIngressSettingsController = ports.CloudflareIngressSettingsController

type DashboardAggregationRepository = ports.DashboardAggregationRepository

type DashboardStatsCache = ports.DashboardStatsCache

type ImageStorage = ports.ImageStorage

type ImageStorageFactory = ports.ImageStorageFactory

type ImageTaskStore = ports.ImageTaskStore

type ModelPlazaHealthCache = ports.ModelPlazaHealthCache

type ModelPlazaHealthRepository = ports.ModelPlazaHealthRepository

type QuotaFetcher = ports.QuotaFetcher

type UserAttributeDefinitionRepository = ports.UserAttributeDefinitionRepository

type UserAttributeValueRepository = ports.UserAttributeValueRepository

type UserMsgQueueCache = ports.UserMsgQueueCache

type GatewayCache = ports.GatewayCache

type SessionLimitCache = ports.SessionLimitCache

var ErrUserPlatformQuotaNotFound = domain.ErrUserPlatformQuotaNotFound
