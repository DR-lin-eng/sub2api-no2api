package settings

import (
	"encoding/json"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

func (s *SettingService) applyGatewaySettings(result *SystemSettings, settings map[string]string) {
	result.ImageIndependentSchedulingEnabled = strings.EqualFold(strings.TrimSpace(settings[domain.SettingKeyImageIndependentSchedulingEnabled]), "true")
	result.OpenAIImagesLegacyEnabled = strings.EqualFold(settings[domain.SettingKeyOpenAIImagesLegacyEnabled], "true")
	result.OpenAIRequestTimezoneEnabled, result.OpenAIRequestTimezone = s.resolveOpenAIRequestTimezoneSettings(settings)
	result.OpenAILocationEnabled, result.OpenAILocationLatitude, result.OpenAILocationLongitude = s.resolveOpenAILocationSettings(settings)
	result.OpenAIOAuthForceRelayEnabled = strings.EqualFold(strings.TrimSpace(settings[domain.SettingKeyOpenAIOAuthForceRelayEnabled]), "true")
	result.OpenAIOAuthForceRelayBaseURL = strings.TrimSpace(settings[domain.SettingKeyOpenAIOAuthForceRelayBaseURL])
	if result.OpenAIOAuthForceRelayBaseURL == "" && !result.OpenAIOAuthForceRelayEnabled {
		result.OpenAIOAuthForceRelayBaseURL = DefaultOpenAIOAuthForceRelayBaseURL
	}
	if value, ok := settings[domain.SettingKeyOpenAIOAuthAttestationEnabled]; ok && strings.TrimSpace(value) != "" {
		result.OpenAIOAuthAttestationEnabled = strings.EqualFold(strings.TrimSpace(value), "true")
	} else if s != nil && s.cfg != nil {
		// Existing installations may predate the persisted setting. Preserve
		// the deployment config until an administrator saves the new switch.
		result.OpenAIOAuthAttestationEnabled = s.cfg.Gateway.OpenAIOAuthAttestationEnabled
	}
	result.OpenAILenovoAttributionEnabled = strings.EqualFold(strings.TrimSpace(settings[domain.SettingKeyOpenAILenovoAttributionEnabled]), "true")
	if value, ok := settings[domain.SettingKeyOpenAIWSModeRouterV2Enabled]; ok && strings.TrimSpace(value) != "" {
		result.OpenAIWSModeRouterV2Enabled = strings.EqualFold(strings.TrimSpace(value), "true")
	} else {
		result.OpenAIWSModeRouterV2Enabled = s.defaultOpenAIWSModeRouterV2Enabled()
	}
	if value, ok := settings[domain.SettingKeyOpenAIVisibleOutputTTFTEnabled]; ok && strings.TrimSpace(value) != "" {
		result.OpenAIVisibleOutputTTFTEnabled = strings.EqualFold(strings.TrimSpace(value), "true")
	} else {
		result.OpenAIVisibleOutputTTFTEnabled = true
	}
	// Gateway forwarding behavior (defaults: fingerprint=true, metadata_passthrough=false,
	// cch_signing=false, claude_oauth_system_prompt_injection=true)
	if v, ok := settings[domain.SettingKeyEnableFingerprintUnification]; ok && v != "" {
		result.EnableFingerprintUnification = v == "true"
	} else {
		result.EnableFingerprintUnification = true // default: enabled (current behavior)
	}
	result.EnableMetadataPassthrough = settings[domain.SettingKeyEnableMetadataPassthrough] == "true"
	result.EnableCCHSigning = settings[domain.SettingKeyEnableCCHSigning] == "true"
	if v, ok := settings[domain.SettingKeyEnableClaudeOAuthSystemPromptInjection]; ok && v != "" {
		result.EnableClaudeOAuthSystemPromptInjection = v == "true"
	} else {
		result.EnableClaudeOAuthSystemPromptInjection = true
	}
	result.ClaudeOAuthSystemPrompt = settings[domain.SettingKeyClaudeOAuthSystemPrompt]
	result.ClaudeOAuthSystemPromptBlocks = settings[domain.SettingKeyClaudeOAuthSystemPromptBlocks]
	result.EnableAnthropicCacheTTL1hInjection = settings[domain.SettingKeyEnableAnthropicCacheTTL1hInjection] == "true"
	if v, ok := settings[domain.SettingKeyRewriteMessageCacheControl]; ok && v != "" {
		result.RewriteMessageCacheControl = v == "true"
	} else {
		result.RewriteMessageCacheControl = s.defaultRewriteMessageCacheControl()
	}
	if v, ok := settings[domain.SettingKeyEnableClientDatelineNormalization]; ok && v != "" {
		result.EnableClientDatelineNormalization = v == "true"
	} else {
		result.EnableClientDatelineNormalization = true
	}
	result.AntigravityUserAgentVersion = antigravity.NormalizeUserAgentVersion(settings[domain.SettingKeyAntigravityUserAgentVersion])
	result.OpenAICodexUserAgent = strings.TrimSpace(settings[domain.SettingKeyOpenAICodexUserAgent])
	result.OpenAICodexClientVersion = NormalizeCodexClientVersion(settings[domain.SettingKeyOpenAICodexClientVersion])
	result.OpenAICodexClientVersionSynced = NormalizeCodexClientVersion(settings[domain.SettingKeyOpenAICodexClientVersionSynced])
	if value := strings.TrimSpace(settings[domain.SettingKeyOpenAICodexVersionAutoSyncEnabled]); value != "" {
		result.OpenAICodexVersionAutoSyncEnabled = value == "true"
	} else {
		result.OpenAICodexVersionAutoSyncEnabled = true
	}
	// codex_cli_only 加固
	result.MinCodexVersion = settings[domain.SettingKeyMinCodexVersion]
	result.MaxCodexVersion = settings[domain.SettingKeyMaxCodexVersion]
	result.CodexCLIOnlyBlacklist = settings[domain.SettingKeyCodexCLIOnlyBlacklist]
	result.CodexCLIOnlyWhitelist = settings[domain.SettingKeyCodexCLIOnlyWhitelist]
	result.CodexCLIOnlyAllowAppServerClients = settings[domain.SettingKeyCodexCLIOnlyAllowAppServerClients] == "true"
	if raw := strings.TrimSpace(settings[domain.SettingKeyCodexCLIOnlyEngineFingerprintSignals]); raw != "" {
		result.CodexCLIOnlyEngineFingerprintSignals = raw
	} else {
		result.CodexCLIOnlyEngineFingerprintSignals = openai.DefaultEngineFingerprintSignalsJSON() // 缺失/空 → 展示默认种子
	}

	// Web search emulation: quick enabled check from the JSON config
	if raw := settings[domain.SettingKeyWebSearchEmulationConfig]; raw != "" {
		var wsCfg WebSearchEmulationConfig
		if err := json.Unmarshal([]byte(raw), &wsCfg); err == nil {
			result.WebSearchEmulationEnabled = wsCfg.Enabled && len(wsCfg.Providers) > 0
		}
	}
	result.PaymentVisibleMethodAlipaySource = NormalizeVisibleMethodSource("alipay", settings[SettingPaymentVisibleMethodAlipaySource])
	result.PaymentVisibleMethodWxpaySource = NormalizeVisibleMethodSource("wxpay", settings[SettingPaymentVisibleMethodWxpaySource])
	result.PaymentVisibleMethodAlipayEnabled = settings[SettingPaymentVisibleMethodAlipayEnabled] == "true"
	result.PaymentVisibleMethodWxpayEnabled = settings[SettingPaymentVisibleMethodWxpayEnabled] == "true"
	result.OpenAILowUpstreamRatePriorityEnabled = settings[domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled] == "true"
	result.OpenAIOAuthSchedulingRateMultiplier = ParseOpenAIOAuthSchedulingRateMultiplier(settings[domain.SettingKeyOpenAIOAuthSchedulingRateMultiplier])
	result.OpenAIOAuthSchedulingUseAccountRate = settings[domain.SettingKeyOpenAIOAuthSchedulingUseAccountRate] == "true"
	result.OpenAISchedulingAccountRateFallbackEnabled = settings[domain.SettingKeyOpenAISchedulingAccountRateFallbackEnabled] == "true"
	result.OpenAIContentSessionBurstBalanceEnabled = settings[domain.SettingKeyOpenAIContentSessionBurstBalanceEnabled] == "true"
	result.OpenAISessionIDRateLimitEnabled = settings[domain.SettingKeyOpenAISessionIDRateLimitEnabled] == "true"
	result.OpenAISessionIDRateLimitPerMinute = ParseOpenAISessionIDRateLimitPerMinute(settings[domain.SettingKeyOpenAISessionIDRateLimitPerMinute])
	result.OpenAIOAuthGatewayRateLimitEnabled = settings[domain.SettingKeyOpenAIOAuthGatewayRateLimitEnabled] == "true"
	result.OpenAIOAuthGatewayRateLimitRPM = ParseOpenAIOAuthGatewayRateLimitValue(settings[domain.SettingKeyOpenAIOAuthGatewayRateLimitRPM], 60)
	result.OpenAIOAuthGatewayRateLimitBurst = ParseOpenAIOAuthGatewayRateLimitValue(settings[domain.SettingKeyOpenAIOAuthGatewayRateLimitBurst], 5)
	result.OpenAIRequestIntegrityObserveEnabled = settings[domain.SettingKeyOpenAIRequestIntegrityObserveEnabled] == "true"
	result.OpenAIAdvancedSchedulerEnabled = settings[OpenAIAdvancedSchedulerSettingKey] == "true"
	result.OpenAIAdvancedSchedulerStickyWeightedEnabled = settings[domain.SettingKeyOpenAIAdvancedSchedulerStickyWeightedEnabled] == "true"
	result.OpenAIAdvancedSchedulerSubscriptionPriorityEnabled = settings[domain.SettingKeyOpenAIAdvancedSchedulerSubscriptionPriorityEnabled] == "true"
	result.OpenAIAdvancedSchedulerLBTopK = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerLBTopK])
	result.OpenAIAdvancedSchedulerWeightPriority = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightPriority])
	result.OpenAIAdvancedSchedulerWeightLoad = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightLoad])
	result.OpenAIAdvancedSchedulerWeightQueue = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightQueue])
	result.OpenAIAdvancedSchedulerWeightErrorRate = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightErrorRate])
	result.OpenAIAdvancedSchedulerWeightTTFT = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightTTFT])
	result.OpenAIAdvancedSchedulerWeightReset = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightReset])
	result.OpenAIAdvancedSchedulerWeightQuotaHeadroom = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightQuotaHeadroom])
	result.OpenAIAdvancedSchedulerWeightUpstreamCost = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightUpstreamCost])
	result.OpenAIAdvancedSchedulerWeightPreviousResponse = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightPreviousResponse])
	result.OpenAIAdvancedSchedulerWeightSessionSticky = strings.TrimSpace(settings[domain.SettingKeyOpenAIAdvancedSchedulerWeightSessionSticky])
	result.OpenAIAdvancedSchedulerEffectiveLBTopK = s.openAIAdvancedSchedulerEffectiveLBTopK()
	effectiveWeights := s.openAIAdvancedSchedulerEffectiveWeights()
	result.OpenAIAdvancedSchedulerEffectiveWeightPriority = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.Priority)
	result.OpenAIAdvancedSchedulerEffectiveWeightLoad = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.Load)
	result.OpenAIAdvancedSchedulerEffectiveWeightQueue = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.Queue)
	result.OpenAIAdvancedSchedulerEffectiveWeightErrorRate = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.ErrorRate)
	result.OpenAIAdvancedSchedulerEffectiveWeightTTFT = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.TTFT)
	result.OpenAIAdvancedSchedulerEffectiveWeightReset = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.Reset)
	result.OpenAIAdvancedSchedulerEffectiveWeightQuotaHeadroom = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.QuotaHeadroom)
	result.OpenAIAdvancedSchedulerEffectiveWeightUpstreamCost = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.UpstreamCost)
	result.OpenAIAdvancedSchedulerEffectiveWeightPreviousResponse = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.PreviousResponse)
	result.OpenAIAdvancedSchedulerEffectiveWeightSessionSticky = formatOpenAIAdvancedSchedulerFloat(effectiveWeights.SessionSticky)
}
