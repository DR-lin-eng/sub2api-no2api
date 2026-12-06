package settings

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func writeNotificationSystemSettingUpdates(updates map[string]string, settings *SystemSettings) error {
	updates[domain.SettingKeyBalanceLowNotifyEnabled] = strconv.FormatBool(settings.BalanceLowNotifyEnabled)
	updates[domain.SettingKeyBalanceLowNotifyThreshold] = strconv.FormatFloat(settings.BalanceLowNotifyThreshold, 'f', 8, 64)
	updates[domain.SettingKeyBalanceLowNotifyRechargeURL] = settings.BalanceLowNotifyRechargeURL
	updates[domain.SettingKeySubscriptionExpiryNotifyEnabled] = strconv.FormatBool(settings.SubscriptionExpiryNotifyEnabled)
	updates[domain.SettingKeyAccountQuotaNotifyEnabled] = strconv.FormatBool(settings.AccountQuotaNotifyEnabled)
	updates[domain.SettingKeyAccountQuotaNotifyEmails] = MarshalNotifyEmails(settings.AccountQuotaNotifyEmails)

	// A non-nil map keeps the existing whole-replacement semantics.
	if settings.DefaultPlatformQuotas != nil {
		if err := validateDefaultPlatformQuotaMap(settings.DefaultPlatformQuotas); err != nil {
			return err
		}
		blob, err := json.Marshal(settings.DefaultPlatformQuotas)
		if err != nil {
			return fmt.Errorf("marshal default platform quotas: %w", err)
		}
		updates[SettingKeyDefaultPlatformQuotas] = string(blob)
	}
	updates[SettingKeyDefaultPlatformQuotasApplyToAdminCreated] = strconv.FormatBool(settings.DefaultPlatformQuotasApplyToAdminCreated)

	updates[SettingKeyAllowUserViewErrorRequests] = strconv.FormatBool(settings.AllowUserViewErrorRequests)
	updates[SettingKeyAllowUserViewUsageDetails] = strconv.FormatBool(settings.AllowUserViewUsageDetails)
	updates[SettingKeyCNModelCNYPricingEnabled] = strconv.FormatBool(settings.CNModelCNYPricingEnabled)
	return nil
}
