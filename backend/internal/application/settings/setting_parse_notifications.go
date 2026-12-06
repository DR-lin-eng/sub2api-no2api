package settings

import (
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *SettingService) applyNotificationAndVisibilitySettings(result *SystemSettings, settings map[string]string) {
	// 余额、订阅到期与账号限额通知
	result.BalanceLowNotifyEnabled = settings[domain.SettingKeyBalanceLowNotifyEnabled] == "true"
	if v, err := strconv.ParseFloat(settings[domain.SettingKeyBalanceLowNotifyThreshold], 64); err == nil && v >= 0 {
		result.BalanceLowNotifyThreshold = v
	}
	result.BalanceLowNotifyRechargeURL = settings[domain.SettingKeyBalanceLowNotifyRechargeURL]
	result.SubscriptionExpiryNotifyEnabled = !IsFalseSettingValue(settings[domain.SettingKeySubscriptionExpiryNotifyEnabled])

	// 账号限额通知
	result.AccountQuotaNotifyEnabled = settings[domain.SettingKeyAccountQuotaNotifyEnabled] == "true"
	if raw := strings.TrimSpace(settings[domain.SettingKeyAccountQuotaNotifyEmails]); raw != "" {
		result.AccountQuotaNotifyEmails = ParseNotifyEmails(raw)
	}
	if result.AccountQuotaNotifyEmails == nil {
		result.AccountQuotaNotifyEmails = []domain.NotifyEmailEntry{}
	}

	// 系统层默认 platform quota（修复 Bug B：parseSettings 不填充导致回显恒为 nil）
	if raw := settings[SettingKeyDefaultPlatformQuotas]; raw != "" {
		parsed := map[string]*DefaultPlatformQuotaSetting{}
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			slog.Warn("[Setting] parseSettings: unmarshal default_platform_quotas failed", "error", err)
		} else {
			result.DefaultPlatformQuotas = parsed
		}
	}

	result.DefaultPlatformQuotasApplyToAdminCreated = settings[SettingKeyDefaultPlatformQuotasApplyToAdminCreated] == "true" // default false

	result.AllowUserViewErrorRequests = settings[SettingKeyAllowUserViewErrorRequests] == "true" // default false
	result.AllowUserViewUsageDetails = settings[SettingKeyAllowUserViewUsageDetails] == "true"
	result.CNModelCNYPricingEnabled = settings[SettingKeyCNModelCNYPricingEnabled] != "false" // default true
}
