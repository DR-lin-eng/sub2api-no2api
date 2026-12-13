package admin

import appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"

func appendNotificationAndRiskSettingChanges(changed []string, before, after *appsettings.SystemSettings) []string {
	if before.BalanceLowNotifyEnabled != after.BalanceLowNotifyEnabled {
		changed = append(changed, "balance_low_notify_enabled")
	}
	if before.BalanceLowNotifyThreshold != after.BalanceLowNotifyThreshold {
		changed = append(changed, "balance_low_notify_threshold")
	}
	if before.BalanceLowNotifyRechargeURL != after.BalanceLowNotifyRechargeURL {
		changed = append(changed, "balance_low_notify_recharge_url")
	}
	if before.SubscriptionExpiryNotifyEnabled != after.SubscriptionExpiryNotifyEnabled {
		changed = append(changed, "subscription_expiry_notify_enabled")
	}
	if before.AccountQuotaNotifyEnabled != after.AccountQuotaNotifyEnabled {
		changed = append(changed, "account_quota_notify_enabled")
	}
	if !equalNotifyEmailEntries(before.AccountQuotaNotifyEmails, after.AccountQuotaNotifyEmails) {
		changed = append(changed, "account_quota_notify_emails")
	}
	if before.ChannelMonitorEnabled != after.ChannelMonitorEnabled {
		changed = append(changed, "channel_monitor_enabled")
	}
	if before.ChannelMonitorTimelinePoints != after.ChannelMonitorTimelinePoints {
		changed = append(changed, "channel_monitor_timeline_points")
	}
	if before.ChannelMonitorDefaultIntervalSeconds != after.ChannelMonitorDefaultIntervalSeconds {
		changed = append(changed, "channel_monitor_default_interval_seconds")
	}
	if before.ChannelMonitorLatencyUnit != after.ChannelMonitorLatencyUnit {
		changed = append(changed, "channel_monitor_latency_unit")
	}
	if before.ChannelMonitorPublicShareEnabled != after.ChannelMonitorPublicShareEnabled {
		changed = append(changed, "channel_monitor_public_share_enabled")
	}
	if before.ChannelMonitorPublicShareRequireAuth != after.ChannelMonitorPublicShareRequireAuth {
		changed = append(changed, "channel_monitor_public_share_require_auth")
	}
	if before.ChannelMonitorUserGroupScope != after.ChannelMonitorUserGroupScope {
		changed = append(changed, "channel_monitor_user_group_scope")
	}
	if before.ChannelMonitorPassiveMinSamples != after.ChannelMonitorPassiveMinSamples {
		changed = append(changed, "channel_monitor_passive_min_samples")
	}
	if before.ChannelMonitorUserRankingEnabled != after.ChannelMonitorUserRankingEnabled {
		changed = append(changed, "channel_monitor_user_ranking_enabled")
	}
	if before.AvailableChannelsEnabled != after.AvailableChannelsEnabled {
		changed = append(changed, "available_channels_enabled")
	}
	if before.SupportChatEnabled != after.SupportChatEnabled {
		changed = append(changed, "support_chat_enabled")
	}
	if before.SupportChatRetentionEnabled != after.SupportChatRetentionEnabled {
		changed = append(changed, "support_chat_retention_enabled")
	}
	if before.SupportChatRetentionDays != after.SupportChatRetentionDays {
		changed = append(changed, "support_chat_retention_days")
	}
	if before.ModelPlazaEnabled != after.ModelPlazaEnabled {
		changed = append(changed, "model_plaza_enabled")
	}
	if before.ModelPlazaRequireAuth != after.ModelPlazaRequireAuth {
		changed = append(changed, "model_plaza_require_auth")
	}
	if before.ModelPlazaAutoPublicModels != after.ModelPlazaAutoPublicModels {
		changed = append(changed, "model_plaza_auto_public_models")
	}
	if before.ModelPlazaDescription != after.ModelPlazaDescription {
		changed = append(changed, "model_plaza_description")
	}
	if before.MediaStudioEnabled != after.MediaStudioEnabled {
		changed = append(changed, "media_studio_enabled")
	}
	if before.ActivityCenterEnabled != after.ActivityCenterEnabled {
		changed = append(changed, "activity_center_enabled")
	}
	if before.SubscriptionsEnabled != after.SubscriptionsEnabled {
		changed = append(changed, "subscriptions_enabled")
	}
	if before.CustomModelConfigEnabled != after.CustomModelConfigEnabled {
		changed = append(changed, "custom_model_config_enabled")
	}
	if before.IPv6EgressUIEnabled != after.IPv6EgressUIEnabled {
		changed = append(changed, "ipv6_egress_ui_enabled")
	}
	if before.AffiliateEnabled != after.AffiliateEnabled {
		changed = append(changed, "affiliate_enabled")
	}
	if before.RiskControlEnabled != after.RiskControlEnabled {
		changed = append(changed, "risk_control_enabled")
	}
	if before.CyberSessionBlockEnabled != after.CyberSessionBlockEnabled {
		changed = append(changed, "cyber_session_block_enabled")
	}
	if before.CyberSessionBlockTTLSeconds != after.CyberSessionBlockTTLSeconds {
		changed = append(changed, "cyber_session_block_ttl_seconds")
	}
	if before.CyberPolicyUserAllowlist != after.CyberPolicyUserAllowlist {
		changed = append(changed, "cyber_policy_user_allowlist")
	}
	return changed
}
