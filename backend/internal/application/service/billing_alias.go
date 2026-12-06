package service

import appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

// Compatibility names retain the pre-migration application API.
type APIKeyQuotaUpdater = appbilling.APIKeyQuotaUpdater

type AccountQuotaReader = appbilling.AccountQuotaReader

type AccountStatsChannelReader = appbilling.AccountStatsChannelReader

var BalanceCaptureRequestID = appbilling.BalanceCaptureRequestID

type BalanceEmailSender = appbilling.BalanceEmailSender

var BalanceHoldRequestID = appbilling.BalanceHoldRequestID

const BalanceHoldStatusPending = appbilling.BalanceHoldStatusPending

const BalanceHoldStatusReleased = appbilling.BalanceHoldStatusReleased

const BalanceHoldStatusSettled = appbilling.BalanceHoldStatusSettled

type BalanceNotifyService = appbilling.BalanceNotifyService

var BalanceReleaseRequestID = appbilling.BalanceReleaseRequestID

type BillingAPIKeyRateLimitLoader = appbilling.BillingAPIKeyRateLimitLoader

type BillingCacheService = appbilling.BillingCacheService

type BillingService = appbilling.BillingService

type CNYPricingToggle = appbilling.CNYPricingToggle

type ChannelMappingResult = appbilling.ChannelMappingResult

type ChannelModelPricingReader = appbilling.ChannelModelPricingReader

type ChannelUsageFields = appbilling.ChannelUsageFields

type CostBreakdown = appbilling.CostBreakdown

type CostInput = appbilling.CostInput

type CreateUsageLogRequest = appbilling.CreateUsageLogRequest

var ErrBalanceHoldCostExceedsHold = appbilling.ErrBalanceHoldCostExceedsHold

var ErrBalanceHoldFailed = appbilling.ErrBalanceHoldFailed

var ErrBalanceHoldInsufficientBalance = appbilling.ErrBalanceHoldInsufficientBalance

var ErrBalanceHoldNotFound = appbilling.ErrBalanceHoldNotFound

var ErrBillingServiceUnavailable = appbilling.ErrBillingServiceUnavailable

var ErrGroupRPMExceeded = appbilling.ErrGroupRPMExceeded

var ErrImagePriceNotConfigured = appbilling.ErrImagePriceNotConfigured

var ErrInflightReservationLimit = appbilling.ErrInflightReservationLimit

var ErrModelPricingUnavailable = appbilling.ErrModelPricingUnavailable

var ErrSubscriptionInvalid = appbilling.ErrSubscriptionInvalid

var ErrUsageBillingAdminReasonRequired = appbilling.ErrUsageBillingAdminReasonRequired

var ErrUsageBillingDeadLetterInvalid = appbilling.ErrUsageBillingDeadLetterInvalid

var ErrUsageBillingDeadLetterNotFound = appbilling.ErrUsageBillingDeadLetterNotFound

var ErrUsageBillingQueueFilterInvalid = appbilling.ErrUsageBillingQueueFilterInvalid

var ErrUsageBillingQueueJobNotFound = appbilling.ErrUsageBillingQueueJobNotFound

var ErrUsageBillingQueueUnavailable = appbilling.ErrUsageBillingQueueUnavailable

var ErrUsageBillingRequestIDRequired = appbilling.ErrUsageBillingRequestIDRequired

var ErrUserPlatformDailyQuotaExhausted = appbilling.ErrUserPlatformDailyQuotaExhausted

var ErrUserPlatformMonthlyQuotaExhausted = appbilling.ErrUserPlatformMonthlyQuotaExhausted

var ErrUserPlatformWeeklyQuotaExhausted = appbilling.ErrUserPlatformWeeklyQuotaExhausted

var ErrUserRPMExceeded = appbilling.ErrUserRPMExceeded

var ErrVideoPriceNotConfigured = appbilling.ErrVideoPriceNotConfigured

var HashAPIKeyAuthCacheKey = appbilling.HashAPIKeyAuthCacheKey

var HashUsageRequestPayload = appbilling.HashUsageRequestPayload

type ImagePriceConfig = appbilling.ImagePriceConfig

const InflightEstimateImage = appbilling.InflightEstimateImage

type InflightEstimateKind = appbilling.InflightEstimateKind

const InflightEstimatePerRequest = appbilling.InflightEstimatePerRequest

type InflightEstimateRequest = appbilling.InflightEstimateRequest

const InflightEstimateToken = appbilling.InflightEstimateToken

const InflightEstimateVideo = appbilling.InflightEstimateVideo

var IsUsageLogCreateDropped = appbilling.IsUsageLogCreateDropped

var IsUsageLogCreateNotPersisted = appbilling.IsUsageLogCreateNotPersisted

type LiteLLMModelPricing = appbilling.LiteLLMModelPricing

type LiteLLMRawEntry = appbilling.LiteLLMRawEntry

var MarkUsageLogCreateDropped = appbilling.MarkUsageLogCreateDropped

var MarkUsageLogCreateNotPersisted = appbilling.MarkUsageLogCreateNotPersisted

type ModelPricingResolver = appbilling.ModelPricingResolver

var NewBalanceNotifyService = appbilling.NewBalanceNotifyService

var NewBillingCacheService = appbilling.NewBillingCacheService

var NewBillingService = appbilling.NewBillingService

var NewModelPricingResolver = appbilling.NewModelPricingResolver

var NewPricingService = appbilling.NewPricingService

var NewUsageCleanupService = appbilling.NewUsageCleanupService

var NewUsageRecordWorkerPool = appbilling.NewUsageRecordWorkerPool

var NewUsageRecordWorkerPoolWithOptions = appbilling.NewUsageRecordWorkerPoolWithOptions

var NewUsageService = appbilling.NewUsageService

var ParseUsageRequestType = appbilling.ParseUsageRequestType

type PricingRemoteClient = appbilling.PricingRemoteClient

type PricingService = appbilling.PricingService

const PricingSourceChannel = appbilling.PricingSourceChannel

const PricingSourceFallback = appbilling.PricingSourceFallback

const PricingSourceGroup = appbilling.PricingSourceGroup

const PricingSourceLiteLLM = appbilling.PricingSourceLiteLLM

var ProvideBalanceNotifyService = appbilling.ProvideBalanceNotifyService

var ProvideBillingCacheService = appbilling.ProvideBillingCacheService

var ProvideBillingService = appbilling.ProvideBillingService

var ProvidePricingService = appbilling.ProvidePricingService

var ProvideUsageCleanupService = appbilling.ProvideUsageCleanupService

var RequestTypeFromInt16 = appbilling.RequestTypeFromInt16

var ShouldBillAfterUsageLogCreate = appbilling.ShouldBillAfterUsageLogCreate

type UsageCleanupDashboard = appbilling.UsageCleanupDashboard

type UsageCleanupService = appbilling.UsageCleanupService

type UsageCleanupTicker = appbilling.UsageCleanupTicker

type UsageLastUsedScheduler = appbilling.UsageLastUsedScheduler

type UsageLogCreateError = appbilling.UsageLogCreateError

type UsageRecordSubmitMode = appbilling.UsageRecordSubmitMode

const UsageRecordSubmitModeBackpressure = appbilling.UsageRecordSubmitModeBackpressure

const UsageRecordSubmitModeDropped = appbilling.UsageRecordSubmitModeDropped

const UsageRecordSubmitModeDroppedStopped = appbilling.UsageRecordSubmitModeDroppedStopped

const UsageRecordSubmitModeEnqueued = appbilling.UsageRecordSubmitModeEnqueued

const UsageRecordSubmitModeSync = appbilling.UsageRecordSubmitModeSync

type UsageRecordTask = appbilling.UsageRecordTask

type UsageRecordWorkerPool = appbilling.UsageRecordWorkerPool

type UsageRecordWorkerPoolOptions = appbilling.UsageRecordWorkerPoolOptions

type UsageRecordWorkerPoolStats = appbilling.UsageRecordWorkerPoolStats

type UsageService = appbilling.UsageService

type UsageStats = appbilling.UsageStats

const UserPlatformQuotaCacheSchemaV1 = appbilling.UserPlatformQuotaCacheSchemaV1

type VideoPriceConfig = appbilling.VideoPriceConfig

var ErrUserPlatformQuotaFKViolation = appbilling.ErrUserPlatformQuotaFKViolation

type FlusherMetrics = appbilling.FlusherMetrics

var GatewayUserPlatformQuotaFlusherStats = appbilling.GatewayUserPlatformQuotaFlusherStats

var NewUserPlatformQuotaUsageFlusher = appbilling.NewUserPlatformQuotaUsageFlusher

var ProvideUserPlatformQuotaUsageFlusher = appbilling.ProvideUserPlatformQuotaUsageFlusher

type QuotaFlushScheduler = appbilling.QuotaFlushScheduler

type UserPlatformQuotaUsageFlusher = appbilling.UserPlatformQuotaUsageFlusher
