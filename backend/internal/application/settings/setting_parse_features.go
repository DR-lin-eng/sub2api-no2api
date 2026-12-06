package settings

import (
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/channelmonitor"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *SettingService) applyFeatureSettings(result *SystemSettings, settings map[string]string) {
	// Model fallback settings
	result.EnableModelFallback = settings[domain.SettingKeyEnableModelFallback] == "true"
	result.FallbackModelAnthropic = s.getStringOrDefault(settings, domain.SettingKeyFallbackModelAnthropic, "claude-3-5-sonnet-20241022")
	result.FallbackModelOpenAI = s.getStringOrDefault(settings, domain.SettingKeyFallbackModelOpenAI, "gpt-4o")
	result.FallbackModelGemini = s.getStringOrDefault(settings, domain.SettingKeyFallbackModelGemini, "gemini-2.5-pro")
	result.FallbackModelAntigravity = s.getStringOrDefault(settings, domain.SettingKeyFallbackModelAntigravity, "gemini-2.5-pro")

	// Identity patch settings (default: enabled, to preserve existing behavior)
	if v, ok := settings[domain.SettingKeyEnableIdentityPatch]; ok && v != "" {
		result.EnableIdentityPatch = v == "true"
	} else {
		result.EnableIdentityPatch = true
	}
	result.IdentityPatchPrompt = settings[domain.SettingKeyIdentityPatchPrompt]

	// Ops monitoring settings (default: enabled, fail-open)
	result.OpsMonitoringEnabled = !IsFalseSettingValue(settings[domain.SettingKeyOpsMonitoringEnabled])
	result.OpsRealtimeMonitoringEnabled = !IsFalseSettingValue(settings[domain.SettingKeyOpsRealtimeMonitoringEnabled])
	result.OpsQueryModeDefault = string(ParseOpsQueryMode(settings[domain.SettingKeyOpsQueryModeDefault]))
	result.OpsMetricsIntervalSeconds = 60
	if raw := strings.TrimSpace(settings[domain.SettingKeyOpsMetricsIntervalSeconds]); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			if v < 60 {
				v = 60
			}
			if v > 3600 {
				v = 3600
			}
			result.OpsMetricsIntervalSeconds = v
		}
	}

	// Channel monitor feature (default: enabled, 60s)
	result.ChannelMonitorEnabled = !IsFalseSettingValue(settings[domain.SettingKeyChannelMonitorEnabled])
	result.ChannelMonitorDefaultIntervalSeconds = parseChannelMonitorInterval(
		settings[domain.SettingKeyChannelMonitorDefaultIntervalSeconds],
	)
	result.ChannelMonitorTimelinePoints = parseChannelMonitorTimelinePoints(
		settings[domain.SettingKeyChannelMonitorTimelinePoints],
	)
	result.ChannelMonitorLatencyUnit = normalizeChannelMonitorLatencyUnit(settings[domain.SettingKeyChannelMonitorLatencyUnit])
	result.ChannelMonitorPublicShareEnabled = settings[domain.SettingKeyChannelMonitorPublicShareEnabled] == "true"
	result.ChannelMonitorPublicShareRequireAuth = settings[domain.SettingKeyChannelMonitorPublicShareRequireAuth] == "true"
	result.ChannelMonitorUserGroupScope = settings[domain.SettingKeyChannelMonitorUserGroupScope] == "true"
	result.ChannelMonitorPassiveMinSamples = channelmonitor.ParseChannelMonitorPassiveMinSamples(settings[domain.SettingKeyChannelMonitorPassiveMinSamples])
	result.ChannelMonitorUserRankingEnabled = settings[domain.SettingKeyChannelMonitorUserRankingEnabled] == "true"

	// Available channels feature (default: disabled; strict true)
	result.AvailableChannelsEnabled = settings[domain.SettingKeyAvailableChannelsEnabled] == "true"

	// Support chat feature (default: disabled; explicit true enables)
	result.SupportChatEnabled = settings[domain.SettingKeySupportChatEnabled] == "true"
	result.SupportChatRetentionEnabled = settings[domain.SettingKeySupportChatRetentionEnabled] == "true"
	result.SupportChatRetentionDays = parseSupportChatRetentionDays(
		settings[domain.SettingKeySupportChatRetentionDays],
	)

	// Model plaza feature (default: disabled and anonymously visible when enabled)
	result.ModelPlazaEnabled = settings[domain.SettingKeyModelPlazaEnabled] == "true"
	result.ModelPlazaRequireAuth = settings[domain.SettingKeyModelPlazaRequireAuth] == "true"
	result.ModelPlazaAutoPublicModels = settings[domain.SettingKeyModelPlazaAutoPublicModels] == "true"
	result.ModelPlazaDescription = settings[domain.SettingKeyModelPlazaDescription]

	// Media Studio feature (default: disabled; strict true)
	result.MediaStudioEnabled = settings[domain.SettingKeyMediaStudioEnabled] == "true"

	// Activity Center feature (default: disabled; strict true)
	result.ActivityCenterEnabled = settings[domain.SettingKeyActivityCenterEnabled] == "true"

	// Subscriptions feature (default: enabled; opt-out)
	result.SubscriptionsEnabled = !IsFalseSettingValue(settings[domain.SettingKeySubscriptionsEnabled])

	// Custom model configuration feature (default: disabled; strict true)
	result.CustomModelConfigEnabled = settings[domain.SettingKeyCustomModelConfigEnabled] == "true"

	// IPv6 egress is an administrator-controlled runtime switch. Databases
	// created before this setting existed have no row, so retain the legacy
	// deployment value until the administrator saves an explicit choice.
	ipv6EgressRaw, configured := settings[domain.SettingKeyIPv6EgressUIEnabled]
	if configured {
		result.IPv6EgressUIEnabled = ipv6EgressRaw == "true"
	} else if s != nil && s.cfg != nil {
		result.IPv6EgressUIEnabled = s.cfg.IPv6Egress.IsEnabled()
	}
	if s != nil {
		s.syncIPv6EgressRuntime(result.IPv6EgressUIEnabled, false)
	}

	// Affiliate (邀请返利) feature (default: disabled; strict true)
	result.AffiliateEnabled = settings[domain.SettingKeyAffiliateEnabled] == "true"

	// 风控中心功能（默认关闭，严格 true 才启用）
	result.RiskControlEnabled = settings[domain.SettingKeyRiskControlEnabled] == "true"

	// cyber 会话屏蔽（默认关闭，TTL 默认 3600s）
	result.CyberSessionBlockEnabled = settings[domain.SettingKeyCyberSessionBlockEnabled] == "true"
	if v, err := strconv.Atoi(strings.TrimSpace(settings[domain.SettingKeyCyberSessionBlockTTLSeconds])); err == nil && v > 0 {
		result.CyberSessionBlockTTLSeconds = v
	} else {
		result.CyberSessionBlockTTLSeconds = 3600
	}
	result.CyberPolicyUserAllowlist = settings[domain.SettingKeyCyberPolicyUserAllowlist]

	// Claude Code version check
	result.MinClaudeCodeVersion = settings[domain.SettingKeyMinClaudeCodeVersion]
	result.MaxClaudeCodeVersion = settings[domain.SettingKeyMaxClaudeCodeVersion]

	// 分组隔离
	result.AllowUngroupedKeyScheduling = settings[domain.SettingKeyAllowUngroupedKeyScheduling] == "true"
	result.SchedulerV2Enabled = settings[domain.SettingKeySchedulerV2Enabled] == "true"
	result.SchedulerV2CandidateLimit, result.SchedulerV2ScanLimit = ParseSchedulerV2Limits(
		settings[domain.SettingKeySchedulerV2CandidateLimit],
		settings[domain.SettingKeySchedulerV2ScanLimit],
	)
	requestPrioritySettings := parseRequestPriorityAdmissionSettings(settings)
	result.RequestPriorityAdmissionEnabled = requestPrioritySettings.Enabled
	result.RequestPriorityPendingLimitPerInstance = requestPrioritySettings.PendingLimitPerInstance
	result.RequestPriorityPendingMiBPerInstance = requestPrioritySettings.PendingMiBPerInstance
	if result.SchedulerV2Enabled {
		result.SchedulerV2Status = SchedulerEngineStatusBuilding
	} else {
		result.SchedulerV2Status = SchedulerEngineStatusDisabled
	}
}
