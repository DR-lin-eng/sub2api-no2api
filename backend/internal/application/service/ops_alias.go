package service

import (
	ops "github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

// Compatibility names retain the pre-migration application API.
type AccountAvailability = ops.AccountAvailability

type AccountConcurrencyInfo = ops.AccountConcurrencyInfo

var CategoryToFilter = ops.CategoryToFilter

type CleanupReloader = ops.CleanupReloader

var DefaultOpenAISessionIDRateMetrics = ops.DefaultOpenAISessionIDRateMetrics

var ErrOpsDisabled = ops.ErrOpsDisabled

var ErrOpsPreaggregatedNotPopulated = ops.ErrOpsPreaggregatedNotPopulated

var GetOpsStreamError = ops.GetOpsStreamError

type GroupAvailability = ops.GroupAvailability

type GroupConcurrencyInfo = ops.GroupConcurrencyInfo

var HasOpsClientBusinessLimited = ops.HasOpsClientBusinessLimited

var IsResponseCommitted = ops.IsResponseCommitted

var MapUserErrorCategory = ops.MapUserErrorCategory

var MarkOpsClientBusinessLimited = ops.MarkOpsClientBusinessLimited

var MarkOpsStreamError = ops.MarkOpsStreamError

var MarkOpsStreamErrorValue = ops.MarkOpsStreamErrorValue

var MarkOpsStreamFailure = ops.MarkOpsStreamFailure

var MarkResponseCommitted = ops.MarkResponseCommitted

var NewOpenAISessionIDRateMetrics = ops.NewOpenAISessionIDRateMetrics

var NewOpsAggregationService = ops.NewOpsAggregationService

var NewOpsAlertEvaluatorService = ops.NewOpsAlertEvaluatorService

var NewOpsCleanupService = ops.NewOpsCleanupService

var NewOpsIngressRejectAggregator = ops.NewOpsIngressRejectAggregator

var NewOpsMetricsCollector = ops.NewOpsMetricsCollector

var NewOpsScheduledReportService = ops.NewOpsScheduledReportService

var NewOpsServiceCore = ops.NewOpsServiceCore

var NewOpsSystemLogSink = ops.NewOpsSystemLogSink

type OpenAISessionIDRateMetrics = ops.OpenAISessionIDRateMetrics

type OpsAPIKeyHealthReader = ops.OpsAPIKeyHealthReader

type OpsAccountAvailability = ops.OpsAccountAvailability

type OpsAdminReader = ops.OpsAdminReader

type OpsAggregationService = ops.OpsAggregationService

type OpsAlertEvaluatorService = ops.OpsAlertEvaluatorService

type OpsAlertRuntimeSettings = ops.OpsAlertRuntimeSettings

type OpsAlertSilenceEntry = ops.OpsAlertSilenceEntry

type OpsAlertSilencingSettings = ops.OpsAlertSilencingSettings

const OpsAlertStatusFiring = ops.OpsAlertStatusFiring

const OpsAlertStatusManualResolved = ops.OpsAlertStatusManualResolved

const OpsAlertStatusResolved = ops.OpsAlertStatusResolved

const OpsAuthLatencyMsKey = ops.OpsAuthLatencyMsKey

type OpsAuthOutboxHealthReader = ops.OpsAuthOutboxHealthReader

type OpsCleanupService = ops.OpsCleanupService

const OpsClientBusinessLimitedKey = ops.OpsClientBusinessLimitedKey

var OpsClientBusinessLimitedReason = ops.OpsClientBusinessLimitedReason

const OpsClientBusinessLimitedReasonAPIKeyGroupUnassigned = ops.OpsClientBusinessLimitedReasonAPIKeyGroupUnassigned

const OpsClientBusinessLimitedReasonAPIKeyGroupUnavailable = ops.OpsClientBusinessLimitedReasonAPIKeyGroupUnavailable

const OpsClientBusinessLimitedReasonIPRestriction = ops.OpsClientBusinessLimitedReasonIPRestriction

const OpsClientBusinessLimitedReasonKey = ops.OpsClientBusinessLimitedReasonKey

const OpsClientBusinessLimitedReasonLocalFeatureGate = ops.OpsClientBusinessLimitedReasonLocalFeatureGate

const OpsClientBusinessLimitedReasonLocalModelConfiguration = ops.OpsClientBusinessLimitedReasonLocalModelConfiguration

const OpsClientBusinessLimitedReasonLocalPolicyDenied = ops.OpsClientBusinessLimitedReasonLocalPolicyDenied

const OpsClientBusinessLimitedReasonLocalRateLimit = ops.OpsClientBusinessLimitedReasonLocalRateLimit

type OpsConcurrencyReader = ops.OpsConcurrencyReader

type OpsDailyMaintenanceRunner = ops.OpsDailyMaintenanceRunner

type OpsDashboardCoreSnapshot = ops.OpsDashboardCoreSnapshot

type OpsDistributedLockSettings = ops.OpsDistributedLockSettings

type OpsEmailAlertConfig = ops.OpsEmailAlertConfig

type OpsEmailNotificationConfig = ops.OpsEmailNotificationConfig

type OpsEmailNotificationConfigUpdateRequest = ops.OpsEmailNotificationConfigUpdateRequest

type OpsEmailReportConfig = ops.OpsEmailReportConfig

const OpsErrorLogQueueBodyMaxBytes = ops.OpsErrorLogQueueBodyMaxBytes

type OpsImageGenerationRealtime = ops.OpsImageGenerationRealtime

type OpsImageGenerationResolutionStats = ops.OpsImageGenerationResolutionStats

type OpsImageGenerationStatsResponse = ops.OpsImageGenerationStatsResponse

type OpsIngressRejectAggregator = ops.OpsIngressRejectAggregator

type OpsIngressRejectHealth = ops.OpsIngressRejectHealth

type OpsIngressSettings = ops.OpsIngressSettings

type OpsMailSender = ops.OpsMailSender

type OpsMetricThresholds = ops.OpsMetricThresholds

type OpsMetricsCollector = ops.OpsMetricsCollector

type OpsNetworkBandwidthTrendPoint = ops.OpsNetworkBandwidthTrendPoint

type OpsNetworkBandwidthTrendResponse = ops.OpsNetworkBandwidthTrendResponse

type OpsOAuthPlanExpiryBucket = ops.OpsOAuthPlanExpiryBucket

type OpsOAuthPlanExpiryDistribution = ops.OpsOAuthPlanExpiryDistribution

type OpsOAuthPlanSummary = ops.OpsOAuthPlanSummary

const OpsOpenAIWSConnIDKey = ops.OpsOpenAIWSConnIDKey

const OpsOpenAIWSConnPickMsKey = ops.OpsOpenAIWSConnPickMsKey

const OpsOpenAIWSConnReusedKey = ops.OpsOpenAIWSConnReusedKey

const OpsOpenAIWSQueueWaitMsKey = ops.OpsOpenAIWSQueueWaitMsKey

type OpsRequestDetailList = ops.OpsRequestDetailList

const OpsRequestKindError = ops.OpsRequestKindError

const OpsRequestKindSuccess = ops.OpsRequestKindSuccess

const OpsResponseLatencyMsKey = ops.OpsResponseLatencyMsKey

const OpsRoutingLatencyMsKey = ops.OpsRoutingLatencyMsKey

type OpsRuntimeLogConfig = ops.OpsRuntimeLogConfig

type OpsRuntimeSettingsRefreshHealth = ops.OpsRuntimeSettingsRefreshHealth

type OpsScheduledReportService = ops.OpsScheduledReportService

type OpsService = ops.OpsService

const OpsSkipPassthroughKey = ops.OpsSkipPassthroughKey

type OpsStreamError = ops.OpsStreamError

const OpsStreamErrorKey = ops.OpsStreamErrorKey

type OpsSystemLogSink = ops.OpsSystemLogSink

type OpsSystemLogSinkHealth = ops.OpsSystemLogSinkHealth

const OpsTimeToFirstTokenMsKey = ops.OpsTimeToFirstTokenMsKey

const OpsUpstreamErrorDetailKey = ops.OpsUpstreamErrorDetailKey

const OpsUpstreamErrorMessageKey = ops.OpsUpstreamErrorMessageKey

const OpsUpstreamErrorsKey = ops.OpsUpstreamErrorsKey

const OpsUpstreamLatencyMsKey = ops.OpsUpstreamLatencyMsKey

const OpsUpstreamStatusCodeKey = ops.OpsUpstreamStatusCodeKey

var ParseOpsUpstreamErrors = ops.ParseOpsUpstreamErrors

type PlatformAvailability = ops.PlatformAvailability

type PlatformConcurrencyInfo = ops.PlatformConcurrencyInfo

var ProvideOpsAggregationService = ops.ProvideOpsAggregationService

var ProvideOpsAlertEvaluatorService = ops.ProvideOpsAlertEvaluatorService

var ProvideOpsCleanupService = ops.ProvideOpsCleanupService

var ProvideOpsIngressRejectAggregator = ops.ProvideOpsIngressRejectAggregator

var ProvideOpsMetricsCollector = ops.ProvideOpsMetricsCollector

var ProvideOpsScheduledReportService = ops.ProvideOpsScheduledReportService

var ProvideOpsSystemLogSink = ops.ProvideOpsSystemLogSink

const ResponseCommittedKey = ops.ResponseCommittedKey

var SanitizeOpsErrorBodyForQueue = ops.SanitizeOpsErrorBodyForQueue

var SanitizeOpsUpstreamErrorsForQueue = ops.SanitizeOpsUpstreamErrorsForQueue

type SessionIDGrowthInfo = ops.SessionIDGrowthInfo

var SessionIDGrowthInfoFromAccounts = ops.SessionIDGrowthInfoFromAccounts

var SetOpsLatencyMs = ops.SetOpsLatencyMs

var SetOpsUpstreamError = ops.SetOpsUpstreamError

const SettingKeyOpsMetricThresholds = ops.SettingKeyOpsMetricThresholds

var ToUserErrorRequest = ops.ToUserErrorRequest

var ToUserErrorRequestDetail = ops.ToUserErrorRequestDetail

type UserConcurrencyInfo = ops.UserConcurrencyInfo

type UserErrorRequest = ops.UserErrorRequest

type UserErrorRequestDetail = ops.UserErrorRequestDetail

type UserErrorRequestList = ops.UserErrorRequestList

// NewOpsService retains the established construction API while the root still
// orders gateway initialization before the monitoring runtime.
func NewOpsService(opsRepo OpsRepository, settingRepo SettingRepository, cfg *config.Config, accountRepo AccountRepository, userRepo UserRepository, concurrencyService *ConcurrencyService, gatewayService *GatewayService, openAIGatewayService *OpenAIGatewayService, geminiCompatService *GeminiMessagesCompatService, antigravityGatewayService *AntigravityGatewayService, systemLogSink *OpsSystemLogSink) *OpsService {
	return ops.NewOpsServiceCore(opsRepo, settingRepo, cfg, accountRepo, userRepo, concurrencyService, systemLogSink)
}
