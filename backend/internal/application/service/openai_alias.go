package service

import openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"

// Compatibility names retain the pre-migration application API.
type ChatGPTAccountInfo = openaiupstream.ChatGPTAccountInfo

var ErrSparkShadowResetNotSupported = openaiupstream.ErrSparkShadowResetNotSupported

var NewOAuthModelSyncService = openaiupstream.NewOAuthModelSyncService

var NewOAuthModelSyncServiceFromConfig = openaiupstream.NewOAuthModelSyncServiceFromConfig

var NewOpenAIOAuthService = openaiupstream.NewOpenAIOAuthService

var NewOpenAIQuotaService = openaiupstream.NewOpenAIQuotaService

var NewOpenAITokenProvider = openaiupstream.NewOpenAITokenProvider

var NewOpenAITokenRefresher = openaiupstream.NewOpenAITokenRefresher

var NewOpenAIUsageSyncService = openaiupstream.NewOpenAIUsageSyncService

var NormalizeOpenAIPersonalAccessTokenCredentials = openaiupstream.NormalizeOpenAIPersonalAccessTokenCredentials

type OAuthModelSyncFetcher = openaiupstream.OAuthModelSyncFetcher

type OAuthModelSyncModelsCacheInvalidator = openaiupstream.OAuthModelSyncModelsCacheInvalidator

type OAuthModelSyncOptions = openaiupstream.OAuthModelSyncOptions

type OAuthModelSyncService = openaiupstream.OAuthModelSyncService

type OAuthModelSyncStats = openaiupstream.OAuthModelSyncStats

const OAuthSupportedModelsSyncedAtExtraKey = openaiupstream.OAuthSupportedModelsSyncedAtExtraKey

const OpenAIAuthFlowCodex = openaiupstream.OpenAIAuthFlowCodex

const OpenAIAuthFlowSIWC = openaiupstream.OpenAIAuthFlowSIWC

type OpenAIAuthURLResult = openaiupstream.OpenAIAuthURLResult

type OpenAICredits = openaiupstream.OpenAICredits

type OpenAIExchangeCodeInput = openaiupstream.OpenAIExchangeCodeInput

type OpenAIOAuthService = openaiupstream.OpenAIOAuthService

const OpenAIQuotaCreditsSnapshotKey = openaiupstream.OpenAIQuotaCreditsSnapshotKey

type OpenAIQuotaService = openaiupstream.OpenAIQuotaService

type OpenAIQuotaTLSProfileResolver = openaiupstream.OpenAIQuotaTLSProfileResolver

type OpenAIRateLimitSnapshot = openaiupstream.OpenAIRateLimitSnapshot

type OpenAIRefreshCoordinator = openaiupstream.OpenAIRefreshCoordinator

type OpenAITokenProvider = openaiupstream.OpenAITokenProvider

type OpenAITokenRefresher = openaiupstream.OpenAITokenRefresher

type OpenAIUsageDetails = openaiupstream.OpenAIUsageDetails

type OpenAIUsageDetailsRequest = openaiupstream.OpenAIUsageDetailsRequest

type OpenAIUsagePushEvent = openaiupstream.OpenAIUsagePushEvent

type OpenAIUsageSyncService = openaiupstream.OpenAIUsageSyncService

type OpenAIUsageThread = openaiupstream.OpenAIUsageThread

var ProvideOpenAIOAuthService = openaiupstream.ProvideOpenAIOAuthService

var ProvideOpenAITokenProvider = openaiupstream.ProvideOpenAITokenProvider

type UpstreamModelSyncError = openaiupstream.UpstreamModelSyncError

type UpstreamModelSyncErrorKind = openaiupstream.UpstreamModelSyncErrorKind
