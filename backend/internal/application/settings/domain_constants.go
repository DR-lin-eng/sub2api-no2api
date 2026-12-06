package settings

import (
	"fmt"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Affiliate rebate settings
const (
	AffiliateRebateRateDefault          = 20.0
	AffiliateRebateRateMin              = 0.0
	AffiliateRebateRateMax              = 100.0
	AffiliateEnabledDefault             = false // 邀请返利总开关默认关闭
	AffiliateRebateFreezeHoursDefault   = 0     // 0 = 不冻结（向后兼容）
	AffiliateRebateFreezeHoursMax       = 720   // 最大 30 天
	AffiliateRebateDurationDaysDefault  = 0     // 0 = 永久有效
	AffiliateRebateDurationDaysMax      = 3650  // ~10 年
	AffiliateRebatePerInviteeCapDefault = 0.0   // 0 = 无上限
	AdminRechargeRebateEnabledDefault   = false // 管理员充值默认不产生返利
)

// AllowedQuotaPlatforms 是允许设置 user × platform quota 的平台列表，派生自
// domain 平台清单；ent/schema/user_platform_quota.go 校验与迁移 CHECK 同步维护。
var AllowedQuotaPlatforms = domain.ConcretePlatformIDs()

// IsAllowedQuotaPlatform 报告 s 是否为合法的 quota platform 标识。
func IsAllowedQuotaPlatform(s string) bool {
	for _, p := range AllowedQuotaPlatforms {
		if p == s {
			return true
		}
	}
	return false
}

// SettingKeyDefaultPlatformQuotas —— 系统全局：每用户 × 平台日/周/月 USD 上限（JSON）。
// 值为 map[platform]{daily,weekly,monthly}，null/缺省 = 不限制；0 = 禁用；>0 = USD 上限。
const SettingKeyDefaultPlatformQuotas = "default_platform_quotas"

// SettingKeyDefaultPlatformQuotasApplyToAdminCreated controls whether the
// global default platform quotas are also snapshotted for regular users
// created by an administrator. Default false keeps the signup-only scope.
const SettingKeyDefaultPlatformQuotasApplyToAdminCreated = "default_platform_quotas_apply_to_admin_created"

// SettingKeyAuthSourcePlatformQuotas 返回某 auth source 的 platform quota JSON key。
// 形如 auth_source_default_{source}_platform_quotas
func SettingKeyAuthSourcePlatformQuotas(source string) string {
	return fmt.Sprintf("auth_source_default_%s_platform_quotas", source)
}

// AdminAPIKeyPrefix is the prefix for admin API keys (distinct from user "sk-" keys).
const AdminAPIKeyPrefix = "admin-"

// SettingKeyAllowUserViewErrorRequests controls whether end users can view
// their own failed requests on the usage page. Default false (opt-in).
const SettingKeyAllowUserViewErrorRequests = "allow_user_view_error_requests"

// SettingKeyCNModelCNYPricingEnabled bills Chinese provider models with RMB list prices (default on).
const SettingKeyCNModelCNYPricingEnabled = "cn_model_cny_pricing_enabled"

// SettingKeyAllowUserViewUsageDetails controls whether end users can open
// detailed usage records and billing calculations. Default false (opt-in).
const SettingKeyAllowUserViewUsageDetails = "allow_user_view_usage_details"
