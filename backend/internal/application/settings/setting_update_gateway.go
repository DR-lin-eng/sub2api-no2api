package settings

import (
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
)

func writeGatewaySystemSettingUpdates(updates map[string]string, settings *SystemSettings) error {
	updates[domain.SettingKeyImageIndependentSchedulingEnabled] = strconv.FormatBool(settings.ImageIndependentSchedulingEnabled)
	updates[domain.SettingKeyOpenAIImagesLegacyEnabled] = strconv.FormatBool(settings.OpenAIImagesLegacyEnabled)
	updates[domain.SettingKeyOpenAIRequestTimezoneEnabled] = strconv.FormatBool(settings.OpenAIRequestTimezoneEnabled)
	updates[domain.SettingKeyOpenAIRequestTimezone] = strings.TrimSpace(settings.OpenAIRequestTimezone)
	updates[domain.SettingKeyOpenAILocationEnabled] = strconv.FormatBool(settings.OpenAILocationEnabled)
	updates[domain.SettingKeyOpenAILocationLatitude] = strconv.FormatFloat(settings.OpenAILocationLatitude, 'f', -1, 64)
	updates[domain.SettingKeyOpenAILocationLongitude] = strconv.FormatFloat(settings.OpenAILocationLongitude, 'f', -1, 64)
	updates[domain.SettingKeyAllowUngroupedKeyScheduling] = strconv.FormatBool(settings.AllowUngroupedKeyScheduling)
	updates[domain.SettingKeySchedulerV2Enabled] = strconv.FormatBool(settings.SchedulerV2Enabled)
	updates[domain.SettingKeySchedulerV2CandidateLimit] = strconv.Itoa(settings.SchedulerV2CandidateLimit)
	updates[domain.SettingKeySchedulerV2ScanLimit] = strconv.Itoa(settings.SchedulerV2ScanLimit)
	updates[domain.SettingKeyRequestPriorityAdmissionEnabled] = strconv.FormatBool(settings.RequestPriorityAdmissionEnabled)
	updates[domain.SettingKeyRequestPriorityPendingLimitPerInstance] = strconv.Itoa(settings.RequestPriorityPendingLimitPerInstance)
	updates[domain.SettingKeyRequestPriorityPendingMiBPerInstance] = strconv.Itoa(settings.RequestPriorityPendingMiBPerInstance)
	updates[domain.SettingKeyBackendModeEnabled] = strconv.FormatBool(settings.BackendModeEnabled)
	updates[domain.SettingKeyStreamModePerformanceEnabled] = strconv.FormatBool(settings.StreamModePerformanceEnabled)
	updates[domain.SettingKeyOpenAIOAuthForceRelayEnabled] = strconv.FormatBool(settings.OpenAIOAuthForceRelayEnabled)
	updates[domain.SettingKeyOpenAIOAuthForceRelayBaseURL] = strings.TrimSpace(settings.OpenAIOAuthForceRelayBaseURL)
	updates[domain.SettingKeyOpenAIOAuthAttestationEnabled] = strconv.FormatBool(settings.OpenAIOAuthAttestationEnabled)
	updates[domain.SettingKeyOpenAILenovoAttributionEnabled] = strconv.FormatBool(settings.OpenAILenovoAttributionEnabled)
	updates[domain.SettingKeyOpenAIWSModeRouterV2Enabled] = strconv.FormatBool(settings.OpenAIWSModeRouterV2Enabled)
	updates[domain.SettingKeyOpenAIVisibleOutputTTFTEnabled] = strconv.FormatBool(settings.OpenAIVisibleOutputTTFTEnabled)

	updates[domain.SettingKeyEnableFingerprintUnification] = strconv.FormatBool(settings.EnableFingerprintUnification)
	updates[domain.SettingKeyEnableMetadataPassthrough] = strconv.FormatBool(settings.EnableMetadataPassthrough)
	updates[domain.SettingKeyEnableCCHSigning] = strconv.FormatBool(settings.EnableCCHSigning)
	updates[domain.SettingKeyEnableClaudeOAuthSystemPromptInjection] = strconv.FormatBool(settings.EnableClaudeOAuthSystemPromptInjection)
	updates[domain.SettingKeyClaudeOAuthSystemPrompt] = settings.ClaudeOAuthSystemPrompt
	if err := ValidateClaudeOAuthSystemPromptBlocksConfig(settings.ClaudeOAuthSystemPromptBlocks); err != nil {
		return err
	}
	updates[domain.SettingKeyClaudeOAuthSystemPromptBlocks] = settings.ClaudeOAuthSystemPromptBlocks
	updates[domain.SettingKeyEnableAnthropicCacheTTL1hInjection] = strconv.FormatBool(settings.EnableAnthropicCacheTTL1hInjection)
	updates[domain.SettingKeyRewriteMessageCacheControl] = strconv.FormatBool(settings.RewriteMessageCacheControl)
	updates[domain.SettingKeyEnableClientDatelineNormalization] = strconv.FormatBool(settings.EnableClientDatelineNormalization)
	updates[domain.SettingKeyAntigravityUserAgentVersion] = antigravity.NormalizeUserAgentVersion(settings.AntigravityUserAgentVersion)
	updates[domain.SettingKeyOpenAICodexUserAgent] = strings.TrimSpace(settings.OpenAICodexUserAgent)
	updates[domain.SettingKeyOpenAICodexClientVersion] = NormalizeCodexClientVersion(settings.OpenAICodexClientVersion)
	updates[domain.SettingKeyOpenAICodexVersionAutoSyncEnabled] = strconv.FormatBool(settings.OpenAICodexVersionAutoSyncEnabled)
	updates[domain.SettingKeyMinCodexVersion] = strings.TrimSpace(settings.MinCodexVersion)
	updates[domain.SettingKeyMaxCodexVersion] = strings.TrimSpace(settings.MaxCodexVersion)
	updates[domain.SettingKeyCodexCLIOnlyBlacklist] = strings.TrimSpace(settings.CodexCLIOnlyBlacklist)
	updates[domain.SettingKeyCodexCLIOnlyWhitelist] = strings.TrimSpace(settings.CodexCLIOnlyWhitelist)
	updates[domain.SettingKeyCodexCLIOnlyAllowAppServerClients] = strconv.FormatBool(settings.CodexCLIOnlyAllowAppServerClients)
	updates[domain.SettingKeyCodexCLIOnlyEngineFingerprintSignals] = strings.TrimSpace(settings.CodexCLIOnlyEngineFingerprintSignals)
	updates[SettingPaymentVisibleMethodAlipaySource] = settings.PaymentVisibleMethodAlipaySource
	updates[SettingPaymentVisibleMethodWxpaySource] = settings.PaymentVisibleMethodWxpaySource
	updates[domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled] = strconv.FormatBool(settings.OpenAILowUpstreamRatePriorityEnabled)
	updates[domain.SettingKeyOpenAIOAuthSchedulingRateMultiplier] = strconv.FormatFloat(settings.OpenAIOAuthSchedulingRateMultiplier, 'f', -1, 64)
	updates[domain.SettingKeyOpenAIOAuthSchedulingUseAccountRate] = strconv.FormatBool(settings.OpenAIOAuthSchedulingUseAccountRate)
	updates[domain.SettingKeyOpenAISchedulingAccountRateFallbackEnabled] = strconv.FormatBool(settings.OpenAISchedulingAccountRateFallbackEnabled)
	updates[domain.SettingKeyOpenAIContentSessionBurstBalanceEnabled] = strconv.FormatBool(settings.OpenAIContentSessionBurstBalanceEnabled)
	updates[domain.SettingKeyOpenAISessionIDRateLimitEnabled] = strconv.FormatBool(settings.OpenAISessionIDRateLimitEnabled)
	updates[domain.SettingKeyOpenAISessionIDRateLimitPerMinute] = strconv.Itoa(settings.OpenAISessionIDRateLimitPerMinute)
	updates[domain.SettingKeyOpenAIOAuthGatewayRateLimitEnabled] = strconv.FormatBool(settings.OpenAIOAuthGatewayRateLimitEnabled)
	updates[domain.SettingKeyOpenAIOAuthGatewayRateLimitRPM] = strconv.Itoa(settings.OpenAIOAuthGatewayRateLimitRPM)
	updates[domain.SettingKeyOpenAIOAuthGatewayRateLimitBurst] = strconv.Itoa(settings.OpenAIOAuthGatewayRateLimitBurst)
	updates[domain.SettingKeyOpenAIRequestIntegrityObserveEnabled] = strconv.FormatBool(settings.OpenAIRequestIntegrityObserveEnabled)
	updates[OpenAIAdvancedSchedulerSettingKey] = strconv.FormatBool(settings.OpenAIAdvancedSchedulerEnabled)
	updates[domain.SettingKeyOpenAIAdvancedSchedulerStickyWeightedEnabled] = strconv.FormatBool(settings.OpenAIAdvancedSchedulerStickyWeightedEnabled)
	updates[domain.SettingKeyOpenAIAdvancedSchedulerSubscriptionPriorityEnabled] = strconv.FormatBool(settings.OpenAIAdvancedSchedulerSubscriptionPriorityEnabled)
	updates[domain.SettingKeyOpenAIAdvancedSchedulerLBTopK] = settings.OpenAIAdvancedSchedulerLBTopK
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightPriority] = settings.OpenAIAdvancedSchedulerWeightPriority
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightLoad] = settings.OpenAIAdvancedSchedulerWeightLoad
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightQueue] = settings.OpenAIAdvancedSchedulerWeightQueue
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightErrorRate] = settings.OpenAIAdvancedSchedulerWeightErrorRate
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightTTFT] = settings.OpenAIAdvancedSchedulerWeightTTFT
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightReset] = settings.OpenAIAdvancedSchedulerWeightReset
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightQuotaHeadroom] = settings.OpenAIAdvancedSchedulerWeightQuotaHeadroom
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightUpstreamCost] = settings.OpenAIAdvancedSchedulerWeightUpstreamCost
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightPreviousResponse] = settings.OpenAIAdvancedSchedulerWeightPreviousResponse
	updates[domain.SettingKeyOpenAIAdvancedSchedulerWeightSessionSticky] = settings.OpenAIAdvancedSchedulerWeightSessionSticky
	return nil
}
