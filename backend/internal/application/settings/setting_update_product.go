package settings

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/channelmonitor"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func writeProductSystemSettingUpdates(updates map[string]string, settings *SystemSettings) error {
	updates[domain.SettingKeySiteName] = settings.SiteName
	updates[domain.SettingKeySiteLogo] = settings.SiteLogo
	updates[domain.SettingKeySiteSubtitle] = settings.SiteSubtitle
	updates[domain.SettingKeyAPIBaseURL] = settings.APIBaseURL
	updates[domain.SettingKeyContactInfo] = settings.ContactInfo
	updates[domain.SettingKeyDocURL] = settings.DocURL
	updates[domain.SettingKeyHomeContent] = settings.HomeContent
	updates[domain.SettingKeyCompactHomeEnabled] = strconv.FormatBool(settings.CompactHomeEnabled)
	updates[domain.SettingKeyHideCcsImportButton] = strconv.FormatBool(settings.HideCcsImportButton)
	updates[domain.SettingKeyPurchaseSubscriptionEnabled] = strconv.FormatBool(settings.PurchaseSubscriptionEnabled)
	updates[domain.SettingKeyPurchaseSubscriptionURL] = strings.TrimSpace(settings.PurchaseSubscriptionURL)
	tableDefaultPageSize, tablePageSizeOptions := normalizeTablePreferences(
		settings.TableDefaultPageSize,
		settings.TablePageSizeOptions,
	)
	updates[domain.SettingKeyTableDefaultPageSize] = strconv.Itoa(tableDefaultPageSize)
	tablePageSizeOptionsJSON, err := json.Marshal(tablePageSizeOptions)
	if err != nil {
		return fmt.Errorf("marshal table page size options: %w", err)
	}
	updates[domain.SettingKeyTablePageSizeOptions] = string(tablePageSizeOptionsJSON)
	updates[domain.SettingKeyCustomMenuItems] = settings.CustomMenuItems
	updates[domain.SettingKeyCustomEndpoints] = settings.CustomEndpoints

	updates[domain.SettingKeyDefaultConcurrency] = strconv.Itoa(settings.DefaultConcurrency)
	updates[domain.SettingKeyDefaultBalance] = strconv.FormatFloat(settings.DefaultBalance, 'f', 8, 64)
	settings.AffiliateRebateRate = ClampAffiliateRebateRate(settings.AffiliateRebateRate)
	updates[domain.SettingKeyAffiliateRebateRate] = strconv.FormatFloat(settings.AffiliateRebateRate, 'f', 8, 64)
	if settings.AffiliateRebateFreezeHours < 0 {
		settings.AffiliateRebateFreezeHours = AffiliateRebateFreezeHoursDefault
	}
	if settings.AffiliateRebateFreezeHours > AffiliateRebateFreezeHoursMax {
		settings.AffiliateRebateFreezeHours = AffiliateRebateFreezeHoursMax
	}
	updates[domain.SettingKeyAffiliateRebateFreezeHours] = strconv.Itoa(settings.AffiliateRebateFreezeHours)
	if settings.AffiliateRebateDurationDays < 0 {
		settings.AffiliateRebateDurationDays = AffiliateRebateDurationDaysDefault
	}
	if settings.AffiliateRebateDurationDays > AffiliateRebateDurationDaysMax {
		settings.AffiliateRebateDurationDays = AffiliateRebateDurationDaysMax
	}
	updates[domain.SettingKeyAffiliateRebateDurationDays] = strconv.Itoa(settings.AffiliateRebateDurationDays)
	if settings.AffiliateRebatePerInviteeCap < 0 {
		settings.AffiliateRebatePerInviteeCap = AffiliateRebatePerInviteeCapDefault
	}
	updates[domain.SettingKeyAffiliateRebatePerInviteeCap] = strconv.FormatFloat(settings.AffiliateRebatePerInviteeCap, 'f', 8, 64)
	updates[domain.SettingKeyAffiliateAdminRechargeEnabled] = strconv.FormatBool(settings.AdminRechargeRebateEnabled)
	updates[domain.SettingKeyDefaultUserRPMLimit] = strconv.Itoa(settings.DefaultUserRPMLimit)
	defaultSubsJSON, err := json.Marshal(settings.DefaultSubscriptions)
	if err != nil {
		return fmt.Errorf("marshal default subscriptions: %w", err)
	}
	updates[domain.SettingKeyDefaultSubscriptions] = string(defaultSubsJSON)
	return nil
}

func writeFeatureSystemSettingUpdates(updates map[string]string, settings *SystemSettings) {
	updates[domain.SettingKeyEnableModelFallback] = strconv.FormatBool(settings.EnableModelFallback)
	updates[domain.SettingKeyFallbackModelAnthropic] = settings.FallbackModelAnthropic
	updates[domain.SettingKeyFallbackModelOpenAI] = settings.FallbackModelOpenAI
	updates[domain.SettingKeyFallbackModelGemini] = settings.FallbackModelGemini
	updates[domain.SettingKeyFallbackModelAntigravity] = settings.FallbackModelAntigravity

	updates[domain.SettingKeyEnableIdentityPatch] = strconv.FormatBool(settings.EnableIdentityPatch)
	updates[domain.SettingKeyIdentityPatchPrompt] = settings.IdentityPatchPrompt

	updates[domain.SettingKeyOpsMonitoringEnabled] = strconv.FormatBool(settings.OpsMonitoringEnabled)
	updates[domain.SettingKeyOpsRealtimeMonitoringEnabled] = strconv.FormatBool(settings.OpsRealtimeMonitoringEnabled)
	updates[domain.SettingKeyOpsQueryModeDefault] = string(ParseOpsQueryMode(settings.OpsQueryModeDefault))
	if settings.OpsMetricsIntervalSeconds > 0 {
		updates[domain.SettingKeyOpsMetricsIntervalSeconds] = strconv.Itoa(settings.OpsMetricsIntervalSeconds)
	}

	updates[domain.SettingKeyChannelMonitorEnabled] = strconv.FormatBool(settings.ChannelMonitorEnabled)
	if v := clampChannelMonitorInterval(settings.ChannelMonitorDefaultIntervalSeconds); v > 0 {
		updates[domain.SettingKeyChannelMonitorDefaultIntervalSeconds] = strconv.Itoa(v)
	}
	updates[domain.SettingKeyChannelMonitorTimelinePoints] = strconv.Itoa(clampChannelMonitorTimelinePoints(settings.ChannelMonitorTimelinePoints))
	updates[domain.SettingKeyChannelMonitorLatencyUnit] = normalizeChannelMonitorLatencyUnit(settings.ChannelMonitorLatencyUnit)
	updates[domain.SettingKeyChannelMonitorPublicShareEnabled] = strconv.FormatBool(settings.ChannelMonitorPublicShareEnabled)
	updates[domain.SettingKeyChannelMonitorPublicShareRequireAuth] = strconv.FormatBool(settings.ChannelMonitorPublicShareRequireAuth)
	updates[domain.SettingKeyChannelMonitorUserGroupScope] = strconv.FormatBool(settings.ChannelMonitorUserGroupScope)
	updates[domain.SettingKeyChannelMonitorPassiveMinSamples] = strconv.Itoa(channelmonitor.ClampChannelMonitorPassiveMinSamples(settings.ChannelMonitorPassiveMinSamples))
	updates[domain.SettingKeyChannelMonitorUserRankingEnabled] = strconv.FormatBool(settings.ChannelMonitorUserRankingEnabled)
	updates[domain.SettingKeyAvailableChannelsEnabled] = strconv.FormatBool(settings.AvailableChannelsEnabled)
	updates[domain.SettingKeySupportChatEnabled] = strconv.FormatBool(settings.SupportChatEnabled)
	updates[domain.SettingKeySupportChatRetentionEnabled] = strconv.FormatBool(settings.SupportChatRetentionEnabled)
	settings.SupportChatRetentionDays = normalizeSupportChatRetentionDays(settings.SupportChatRetentionDays)
	updates[domain.SettingKeySupportChatRetentionDays] = strconv.Itoa(settings.SupportChatRetentionDays)
	updates[domain.SettingKeyModelPlazaEnabled] = strconv.FormatBool(settings.ModelPlazaEnabled)
	updates[domain.SettingKeyModelPlazaRequireAuth] = strconv.FormatBool(settings.ModelPlazaRequireAuth)
	updates[domain.SettingKeyModelPlazaAutoPublicModels] = strconv.FormatBool(settings.ModelPlazaAutoPublicModels)
	updates[domain.SettingKeyModelPlazaDescription] = settings.ModelPlazaDescription
	updates[domain.SettingKeyMediaStudioEnabled] = strconv.FormatBool(settings.MediaStudioEnabled)
	updates[domain.SettingKeyActivityCenterEnabled] = strconv.FormatBool(settings.ActivityCenterEnabled)
	updates[domain.SettingKeySubscriptionsEnabled] = strconv.FormatBool(settings.SubscriptionsEnabled)
	updates[domain.SettingKeyCustomModelConfigEnabled] = strconv.FormatBool(settings.CustomModelConfigEnabled)
	updates[domain.SettingKeyIPv6EgressUIEnabled] = strconv.FormatBool(settings.IPv6EgressUIEnabled)
	updates[domain.SettingKeyAffiliateEnabled] = strconv.FormatBool(settings.AffiliateEnabled)
	updates[domain.SettingKeyRiskControlEnabled] = strconv.FormatBool(settings.RiskControlEnabled)
	updates[domain.SettingKeyCyberSessionBlockEnabled] = strconv.FormatBool(settings.CyberSessionBlockEnabled)
	if settings.CyberSessionBlockTTLSeconds > 0 {
		updates[domain.SettingKeyCyberSessionBlockTTLSeconds] = strconv.Itoa(settings.CyberSessionBlockTTLSeconds)
	}
	// Handlers reject invalid lists; never persist a partially valid privilege list.
	if allowlist, err := NormalizeCyberPolicyUserAllowlist(settings.CyberPolicyUserAllowlist); err == nil {
		updates[domain.SettingKeyCyberPolicyUserAllowlist] = allowlist
	}
	updates[domain.SettingKeyMinClaudeCodeVersion] = settings.MinClaudeCodeVersion
	updates[domain.SettingKeyMaxClaudeCodeVersion] = settings.MaxClaudeCodeVersion
}
