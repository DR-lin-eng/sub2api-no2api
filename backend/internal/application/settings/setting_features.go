package settings

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const (
	GlobalTempUnschedulableRefreshInterval     = time.Second
	streamModePerformanceRefreshInterval       = 10 * time.Second
	streamResponseHeaderTimeoutRefreshInterval = 10 * time.Second
	streamResponseHeaderTimeoutDBTimeout       = 3 * time.Second
	ThinkingDisplayModeRefreshInterval         = 10 * time.Second
	BetaPolicyRuntimeRefreshInterval           = 10 * time.Second
	betaPolicyRuntimeDBTimeout                 = 3 * time.Second
)

// IsRegistrationEnabled 检查是否开放注册
func (s *SettingService) IsRegistrationEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyRegistrationEnabled)
	if err != nil {
		// 安全默认：如果设置不存在或查询出错，默认关闭注册
		return false
	}
	return value == "true"
}

// IsEmailVerifyEnabled 检查是否开启邮件验证
func (s *SettingService) IsEmailVerifyEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyEmailVerifyEnabled)
	if err != nil {
		return false
	}
	return value == "true"
}

// GetRegistrationEmailSuffixWhitelist returns normalized registration email suffix whitelist.
func (s *SettingService) GetRegistrationEmailSuffixWhitelist(ctx context.Context) []string {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyRegistrationEmailSuffixWhitelist)
	if err != nil {
		return []string{}
	}
	return ParseRegistrationEmailSuffixWhitelist(value)
}

// IsPromoCodeEnabled 检查是否启用优惠码功能
func (s *SettingService) IsPromoCodeEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyPromoCodeEnabled)
	if err != nil {
		return true // 默认启用
	}
	return value != "false"
}

// IsInvitationCodeEnabled 检查是否启用邀请码注册功能
func (s *SettingService) IsInvitationCodeEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyInvitationCodeEnabled)
	if err != nil {
		return false // 默认关闭
	}
	return value == "true"
}

// GetCustomMenuItemsRaw returns the raw JSON string of custom_menu_items setting.
func (s *SettingService) GetCustomMenuItemsRaw(ctx context.Context) string {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyCustomMenuItems)
	if err != nil {
		return "[]"
	}
	return value
}

// IsAffiliateEnabled 检查是否启用邀请返利功能（总开关）
func (s *SettingService) IsAffiliateEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAffiliateEnabled)
	if err != nil {
		return false // 默认关闭
	}
	return value == "true"
}

// IsAffiliateAdminRechargeEnabled reports whether admin balance
// deposits should participate in the affiliate rebate program.
func (s *SettingService) IsAffiliateAdminRechargeEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAffiliateAdminRechargeEnabled)
	if err != nil {
		return AdminRechargeRebateEnabledDefault
	}
	return value == "true"
}

// GetAffiliateRebateRatePercent 读取并 clamp 全局返利比例。
// 解析失败、缺失或越界都回退到 AffiliateRebateRateDefault — 该比例从不抛错，
// 调用方只关心一个可用的数值。
func (s *SettingService) GetAffiliateRebateRatePercent(ctx context.Context) float64 {
	raw, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAffiliateRebateRate)
	if err != nil {
		return AffiliateRebateRateDefault
	}
	rate, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return AffiliateRebateRateDefault
	}
	return ClampAffiliateRebateRate(rate)
}

// GetAffiliateRebateFreezeHours 返回返利冻结期（小时）。
// 返回 0 表示不冻结（向后兼容）。
func (s *SettingService) GetAffiliateRebateFreezeHours(ctx context.Context) int {
	raw, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAffiliateRebateFreezeHours)
	if err != nil {
		return AffiliateRebateFreezeHoursDefault
	}
	hours, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || hours < 0 {
		return AffiliateRebateFreezeHoursDefault
	}
	if hours > AffiliateRebateFreezeHoursMax {
		return AffiliateRebateFreezeHoursMax
	}
	return hours
}

// GetAffiliateRebateDurationDays 返回返利有效期（天）。
// 返回 0 表示永久有效。
func (s *SettingService) GetAffiliateRebateDurationDays(ctx context.Context) int {
	raw, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAffiliateRebateDurationDays)
	if err != nil {
		return AffiliateRebateDurationDaysDefault
	}
	days, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || days < 0 {
		return AffiliateRebateDurationDaysDefault
	}
	if days > AffiliateRebateDurationDaysMax {
		return AffiliateRebateDurationDaysMax
	}
	return days
}

// GetAffiliateRebatePerInviteeCap 返回单人返利上限。
// 返回 0 表示无上限。
func (s *SettingService) GetAffiliateRebatePerInviteeCap(ctx context.Context) float64 {
	raw, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAffiliateRebatePerInviteeCap)
	if err != nil {
		return AffiliateRebatePerInviteeCapDefault
	}
	cap, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || cap < 0 || math.IsNaN(cap) || math.IsInf(cap, 0) {
		return AffiliateRebatePerInviteeCapDefault
	}
	return cap
}

// AffiliateSettings represents the affiliate rebate policy settings managed
// under Users & Commerce -> Affiliate Rebates -> Settings, plus the master
// feature switch state (read-only from the affiliate settings endpoint).
type AffiliateSettings struct {
	AffiliateEnabled             bool    `json:"affiliate_enabled"`
	AdminRechargeRebateEnabled   bool    `json:"affiliate_admin_recharge_enabled"`
	AffiliateRebateRate          float64 `json:"affiliate_rebate_rate"`
	AffiliateRebateFreezeHours   int     `json:"affiliate_rebate_freeze_hours"`
	AffiliateRebateDurationDays  int     `json:"affiliate_rebate_duration_days"`
	AffiliateRebatePerInviteeCap float64 `json:"affiliate_rebate_per_invitee_cap"`
}

// UpdateAffiliateSettingsInput contains optional fields for updating affiliate
// rebate rules without touching unrelated system settings.
type UpdateAffiliateSettingsInput struct {
	AdminRechargeRebateEnabled   *bool    `json:"affiliate_admin_recharge_enabled"`
	AffiliateRebateRate          *float64 `json:"affiliate_rebate_rate"`
	AffiliateRebateFreezeHours   *int     `json:"affiliate_rebate_freeze_hours"`
	AffiliateRebateDurationDays  *int     `json:"affiliate_rebate_duration_days"`
	AffiliateRebatePerInviteeCap *float64 `json:"affiliate_rebate_per_invitee_cap"`
}

// GetAffiliateSettings reads the affiliate feature flag and rebate policy settings.
func (s *SettingService) GetAffiliateSettings(ctx context.Context) *AffiliateSettings {
	return &AffiliateSettings{
		AffiliateEnabled:             s.IsAffiliateEnabled(ctx),
		AdminRechargeRebateEnabled:   s.IsAffiliateAdminRechargeEnabled(ctx),
		AffiliateRebateRate:          s.GetAffiliateRebateRatePercent(ctx),
		AffiliateRebateFreezeHours:   s.GetAffiliateRebateFreezeHours(ctx),
		AffiliateRebateDurationDays:  s.GetAffiliateRebateDurationDays(ctx),
		AffiliateRebatePerInviteeCap: s.GetAffiliateRebatePerInviteeCap(ctx),
	}
}

// UpdateAffiliateSettings persists affiliate rebate policy settings atomically.
func (s *SettingService) UpdateAffiliateSettings(ctx context.Context, input UpdateAffiliateSettingsInput) (*AffiliateSettings, error) {
	current := s.GetAffiliateSettings(ctx)

	adminRecharge := current.AdminRechargeRebateEnabled
	if input.AdminRechargeRebateEnabled != nil {
		adminRecharge = *input.AdminRechargeRebateEnabled
	}

	rebateRate := current.AffiliateRebateRate
	if input.AffiliateRebateRate != nil {
		v := *input.AffiliateRebateRate
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("invalid affiliate_rebate_rate")
		}
		rebateRate = ClampAffiliateRebateRate(v)
	}

	freezeHours := current.AffiliateRebateFreezeHours
	if input.AffiliateRebateFreezeHours != nil {
		freezeHours = *input.AffiliateRebateFreezeHours
		if freezeHours < 0 {
			freezeHours = AffiliateRebateFreezeHoursDefault
		}
		if freezeHours > AffiliateRebateFreezeHoursMax {
			freezeHours = AffiliateRebateFreezeHoursMax
		}
	}

	durationDays := current.AffiliateRebateDurationDays
	if input.AffiliateRebateDurationDays != nil {
		durationDays = *input.AffiliateRebateDurationDays
		if durationDays < 0 {
			durationDays = AffiliateRebateDurationDaysDefault
		}
		if durationDays > AffiliateRebateDurationDaysMax {
			durationDays = AffiliateRebateDurationDaysMax
		}
	}

	perInviteeCap := current.AffiliateRebatePerInviteeCap
	if input.AffiliateRebatePerInviteeCap != nil {
		v := *input.AffiliateRebatePerInviteeCap
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("invalid affiliate_rebate_per_invitee_cap")
		}
		if v < 0 {
			v = AffiliateRebatePerInviteeCapDefault
		}
		perInviteeCap = v
	}

	updates := map[string]string{
		domain.SettingKeyAffiliateAdminRechargeEnabled: strconv.FormatBool(adminRecharge),
		domain.SettingKeyAffiliateRebateRate:           strconv.FormatFloat(rebateRate, 'f', 8, 64),
		domain.SettingKeyAffiliateRebateFreezeHours:    strconv.Itoa(freezeHours),
		domain.SettingKeyAffiliateRebateDurationDays:   strconv.Itoa(durationDays),
		domain.SettingKeyAffiliateRebatePerInviteeCap:  strconv.FormatFloat(perInviteeCap, 'f', 8, 64),
	}

	if err := s.settingRepo.SetMultiple(ctx, updates); err != nil {
		return nil, fmt.Errorf("update affiliate settings: %w", err)
	}
	if s.onUpdate != nil {
		s.onUpdate()
	}

	return &AffiliateSettings{
		AffiliateEnabled:             current.AffiliateEnabled,
		AdminRechargeRebateEnabled:   adminRecharge,
		AffiliateRebateRate:          rebateRate,
		AffiliateRebateFreezeHours:   freezeHours,
		AffiliateRebateDurationDays:  durationDays,
		AffiliateRebatePerInviteeCap: perInviteeCap,
	}, nil
}

// IsPasswordResetEnabled 检查是否启用密码重置功能
// 要求：必须同时开启邮件验证
func (s *SettingService) IsPasswordResetEnabled(ctx context.Context) bool {
	// Password reset requires email verification to be enabled
	if !s.IsEmailVerifyEnabled(ctx) {
		return false
	}
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyPasswordResetEnabled)
	if err != nil {
		return false // 默认关闭
	}
	return value == "true"
}

// IsTotpEnabled 检查是否启用 TOTP 双因素认证功能
func (s *SettingService) IsTotpEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyTotpEnabled)
	if err != nil {
		return false // 默认关闭
	}
	return value == "true"
}

// PasskeyEnabled reports the effective runtime switch. WebAuthn deployment
// configuration remains the security boundary; the database setting can only
// disable a valid configured relying party, never replace or weaken it.
func (s *SettingService) PasskeyEnabled(ctx context.Context) (bool, error) {
	if !s.passkeyConfigured() {
		return false, nil
	}
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyPasskeyEnabled)
	if errors.Is(err, domain.ErrSettingNotFound) {
		return true, nil // configured deployments default to enabled until the admin persists the switch
	}
	if err != nil {
		return false, fmt.Errorf("read passkey setting: %w", err)
	}
	return value == "true", nil
}

// PasskeyConfiguration returns non-secret relying-party configuration for the
// admin status UI. Enabled configurations have already passed Config.Validate.
func (s *SettingService) PasskeyConfiguration() (configured bool, rpID string, origins []string) {
	if s == nil || s.cfg == nil {
		return false, "", []string{}
	}
	origins = append([]string{}, s.cfg.WebAuthn.RPOrigins...)
	return s.cfg.WebAuthn.Enabled,
		strings.TrimSpace(s.cfg.WebAuthn.RPID),
		origins
}

func (s *SettingService) passkeyConfigured() bool {
	return s != nil && s.cfg != nil && s.cfg.WebAuthn.Enabled
}

// passkeySettingEnabled must stay ANDed with passkeyConfigured: a stale
// "true" row after the WebAuthn config is removed would otherwise make the
// admin update gate reject every settings save while the UI toggle is locked.
func (s *SettingService) passkeySettingEnabled(settings map[string]string) bool {
	if !s.passkeyConfigured() {
		return false
	}
	value, ok := settings[domain.SettingKeyPasskeyEnabled]
	if !ok {
		return true
	}
	return value == "true"
}

// IsTotpEncryptionKeyConfigured 检查 TOTP 加密密钥是否已手动配置
// 只有手动配置了密钥才允许在管理后台启用 TOTP 功能
func (s *SettingService) IsTotpEncryptionKeyConfigured() bool {
	return s.cfg.Totp.EncryptionKeyConfigured
}

// IsSessionBindingEnabled 检查会话 IP/UA 绑定是否启用（默认关闭）。
// 开启时会话与登录时的 IP/User-Agent 绑定，任一变化立即失效并撤销该会话。
// 默认关闭：移动网络/多出口 IP 场景下 IP 频繁变化会导致登录后立即掉线。
func (s *SettingService) IsSessionBindingEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeySessionBindingEnabled)
	if err != nil {
		return false // 默认关闭
	}
	return value == "true"
}

// IsStepUpEnabled 检查敏感操作 step-up 2FA 门控是否启用（默认关闭）。
// 开启时账号/代理导出、备份创建/下载、S3 配置修改、提升管理员等操作
// 要求当前会话在有效期内完成过 TOTP step-up 验证。
func (s *SettingService) IsStepUpEnabled(ctx context.Context) bool {
	enabled, _ := s.ReadStepUpEnabled(ctx)
	return enabled
}

// ReadStepUpEnabled distinguishes first installation from an unavailable policy store.
func (s *SettingService) ReadStepUpEnabled(ctx context.Context) (bool, error) {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyStepUpEnabled)
	if errors.Is(err, domain.ErrSettingNotFound) {
		return false, nil
	}
	return value == "true", err
}

// defaultAuditLogRetentionDays 审计日志默认保留天数。
const DefaultAuditLogRetentionDays = 180

// GetAuditLogRetentionDays 审计日志保留天数（<=0 表示永久保留，仅支持手动清空）。
func (s *SettingService) GetAuditLogRetentionDays(ctx context.Context) int {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAuditLogRetentionDays)
	if err != nil {
		return DefaultAuditLogRetentionDays
	}
	return ParseAuditLogRetentionDays(value)
}

// parseAuditLogRetentionDays 解析保留天数配置，空/非法值回退默认值。
func ParseAuditLogRetentionDays(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return DefaultAuditLogRetentionDays
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return DefaultAuditLogRetentionDays
	}
	if n < 0 {
		return 0
	}
	return n
}

// GetSiteName 获取网站名称
func (s *SettingService) GetSiteName(ctx context.Context) string {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeySiteName)
	if err != nil || value == "" {
		return "Sub2API"
	}
	return value
}

// GetDefaultConcurrency 获取默认并发量
func (s *SettingService) GetDefaultConcurrency(ctx context.Context) int {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyDefaultConcurrency)
	if err != nil {
		return s.cfg.Default.UserConcurrency
	}
	if v, err := strconv.Atoi(value); err == nil && v > 0 {
		return v
	}
	return s.cfg.Default.UserConcurrency
}

// GetDefaultBalance 获取默认余额
func (s *SettingService) GetDefaultBalance(ctx context.Context) float64 {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyDefaultBalance)
	if err != nil {
		return s.cfg.Default.UserBalance
	}
	if v, err := strconv.ParseFloat(value, 64); err == nil && v >= 0 {
		return v
	}
	return s.cfg.Default.UserBalance
}

// GetDefaultUserRPMLimit 获取新用户默认 RPM 限制（0 = 不限制）。未配置则返回 0。
func (s *SettingService) GetDefaultUserRPMLimit(ctx context.Context) int {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyDefaultUserRPMLimit)
	if err != nil || value == "" {
		return 0
	}
	if v, err := strconv.Atoi(value); err == nil && v >= 0 {
		return v
	}
	return 0
}

// GetDefaultSubscriptions 获取新用户默认订阅配置列表。
func (s *SettingService) GetDefaultSubscriptions(ctx context.Context) []DefaultSubscriptionSetting {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyDefaultSubscriptions)
	if err != nil {
		return nil
	}
	return ParseDefaultSubscriptions(value)
}

func (s *SettingService) GetAuthSourceDefaultSettings(ctx context.Context) (*AuthSourceDefaultSettings, error) {
	keys := []string{
		domain.SettingKeyAuthSourceDefaultEmailBalance,
		domain.SettingKeyAuthSourceDefaultEmailConcurrency,
		domain.SettingKeyAuthSourceDefaultEmailSubscriptions,
		domain.SettingKeyAuthSourceDefaultEmailGrantOnSignup,
		domain.SettingKeyAuthSourceDefaultEmailGrantOnFirstBind,
		domain.SettingKeyAuthSourceDefaultLinuxDoBalance,
		domain.SettingKeyAuthSourceDefaultLinuxDoConcurrency,
		domain.SettingKeyAuthSourceDefaultLinuxDoSubscriptions,
		domain.SettingKeyAuthSourceDefaultLinuxDoGrantOnSignup,
		domain.SettingKeyAuthSourceDefaultLinuxDoGrantOnFirstBind,
		domain.SettingKeyAuthSourceDefaultOIDCBalance,
		domain.SettingKeyAuthSourceDefaultOIDCConcurrency,
		domain.SettingKeyAuthSourceDefaultOIDCSubscriptions,
		domain.SettingKeyAuthSourceDefaultOIDCGrantOnSignup,
		domain.SettingKeyAuthSourceDefaultOIDCGrantOnFirstBind,
		domain.SettingKeyAuthSourceDefaultWeChatBalance,
		domain.SettingKeyAuthSourceDefaultWeChatConcurrency,
		domain.SettingKeyAuthSourceDefaultWeChatSubscriptions,
		domain.SettingKeyAuthSourceDefaultWeChatGrantOnSignup,
		domain.SettingKeyAuthSourceDefaultWeChatGrantOnFirstBind,
		domain.SettingKeyAuthSourceDefaultGitHubBalance,
		domain.SettingKeyAuthSourceDefaultGitHubConcurrency,
		domain.SettingKeyAuthSourceDefaultGitHubSubscriptions,
		domain.SettingKeyAuthSourceDefaultGitHubGrantOnSignup,
		domain.SettingKeyAuthSourceDefaultGitHubGrantOnFirstBind,
		domain.SettingKeyAuthSourceDefaultGoogleBalance,
		domain.SettingKeyAuthSourceDefaultGoogleConcurrency,
		domain.SettingKeyAuthSourceDefaultGoogleSubscriptions,
		domain.SettingKeyAuthSourceDefaultGoogleGrantOnSignup,
		domain.SettingKeyAuthSourceDefaultGoogleGrantOnFirstBind,
		domain.SettingKeyAuthSourceDefaultDingTalkBalance,
		domain.SettingKeyAuthSourceDefaultDingTalkConcurrency,
		domain.SettingKeyAuthSourceDefaultDingTalkSubscriptions,
		domain.SettingKeyAuthSourceDefaultDingTalkGrantOnSignup,
		domain.SettingKeyAuthSourceDefaultDingTalkGrantOnFirstBind,
		SettingKeyAuthSourcePlatformQuotas("email"),
		SettingKeyAuthSourcePlatformQuotas("linuxdo"),
		SettingKeyAuthSourcePlatformQuotas("oidc"),
		SettingKeyAuthSourcePlatformQuotas("wechat"),
		SettingKeyAuthSourcePlatformQuotas("github"),
		SettingKeyAuthSourcePlatformQuotas("google"),
		SettingKeyAuthSourcePlatformQuotas("dingtalk"),
		domain.SettingKeyForceEmailOnThirdPartySignup,
	}

	settings, err := s.settingRepo.GetMultiple(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("get auth source default settings: %w", err)
	}

	return &AuthSourceDefaultSettings{
		Email:                        parseProviderDefaultGrantSettings(settings, emailAuthSourceDefaultKeys),
		LinuxDo:                      parseProviderDefaultGrantSettings(settings, linuxDoAuthSourceDefaultKeys),
		OIDC:                         parseProviderDefaultGrantSettings(settings, oidcAuthSourceDefaultKeys),
		WeChat:                       parseProviderDefaultGrantSettings(settings, weChatAuthSourceDefaultKeys),
		GitHub:                       parseProviderDefaultGrantSettings(settings, gitHubAuthSourceDefaultKeys),
		Google:                       parseProviderDefaultGrantSettings(settings, googleAuthSourceDefaultKeys),
		DingTalk:                     parseProviderDefaultGrantSettings(settings, dingTalkAuthSourceDefaultKeys),
		ForceEmailOnThirdPartySignup: settings[domain.SettingKeyForceEmailOnThirdPartySignup] == "true",
	}, nil
}

func (s *SettingService) ResolveAuthSourceGrantSettings(ctx context.Context, signupSource string, firstBind bool) (ProviderDefaultGrantSettings, bool, error) {
	result := ProviderDefaultGrantSettings{
		Balance:       s.GetDefaultBalance(ctx),
		Concurrency:   s.GetDefaultConcurrency(ctx),
		Subscriptions: s.GetDefaultSubscriptions(ctx),
	}

	defaults, err := s.GetAuthSourceDefaultSettings(ctx)
	if err != nil {
		return result, false, err
	}

	providerDefaults, ok := authSourceSignupSettings(defaults, signupSource)
	if !ok {
		return result, false, nil
	}

	enabled := providerDefaults.GrantOnSignup
	if firstBind {
		enabled = providerDefaults.GrantOnFirstBind
	}
	if !enabled {
		return result, false, nil
	}

	return mergeProviderDefaultGrantSettings(result, providerDefaults), true, nil
}

func (s *SettingService) UpdateAuthSourceDefaultSettings(ctx context.Context, settings *AuthSourceDefaultSettings) error {
	updates, err := s.buildAuthSourceDefaultUpdates(ctx, settings)
	if err != nil {
		return err
	}
	if len(updates) == 0 {
		return nil
	}

	if err := s.settingRepo.SetMultiple(ctx, updates); err != nil {
		return fmt.Errorf("update auth source default settings: %w", err)
	}
	return nil
}

// IsTurnstileEnabled 检查是否启用 Turnstile 验证
func (s *SettingService) IsTurnstileEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyTurnstileEnabled)
	if err != nil {
		return false
	}
	return value == "true"
}

// IsRecaptchaEnabled 检查是否启用 Google reCAPTCHA。
func (s *SettingService) IsRecaptchaEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyRecaptchaEnabled)
	return err == nil && value == "true"
}

// IsCapEnabled 检查是否启用 Cap。
func (s *SettingService) IsCapEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyCapEnabled)
	return err == nil && value == "true"
}

// IsTencentCaptchaEnabled 检查是否启用腾讯天御验证码。
func (s *SettingService) IsTencentCaptchaEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyTencentCaptchaEnabled)
	return err == nil && value == "true"
}

// IsLocalCaptchaEnabled 检查是否启用本地验证码兜底。缺少设置时默认关闭。
func (s *SettingService) IsLocalCaptchaEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyLocalCaptchaEnabled)
	if err != nil {
		return false
	}
	return value == "true"
}

// GetTurnstileSecretKey 获取 Turnstile Secret Key
func (s *SettingService) GetTurnstileSecretKey(ctx context.Context) string {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyTurnstileSecretKey)
	if err != nil {
		return ""
	}
	return value
}

// GetRecaptchaSecretKey 获取 Google reCAPTCHA Secret Key。
func (s *SettingService) GetRecaptchaSecretKey(ctx context.Context) string {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyRecaptchaSecretKey)
	if err != nil {
		return ""
	}
	return value
}

// GetCapAPIEndpoint 获取 Cap 站点 API Endpoint。
func (s *SettingService) GetCapAPIEndpoint(ctx context.Context) string {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyCapAPIEndpoint)
	if err != nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(value), "/")
}

// GetCapSecretKey 获取 Cap Site Secret Key。
func (s *SettingService) GetCapSecretKey(ctx context.Context) string {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyCapSecretKey)
	if err != nil {
		return ""
	}
	return value
}

const (
	TencentCaptchaRegionCN   = "cn"
	TencentCaptchaRegionINTL = "intl"

	AliyunCaptchaRegionCN  = "cn"
	AliyunCaptchaRegionSGP = "sgp"
)

func NormalizeTencentCaptchaRegion(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), TencentCaptchaRegionINTL) {
		return TencentCaptchaRegionINTL
	}
	return TencentCaptchaRegionCN
}

func NormalizeAliyunCaptchaRegion(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), AliyunCaptchaRegionSGP) {
		return AliyunCaptchaRegionSGP
	}
	return AliyunCaptchaRegionCN
}

func (s *SettingService) GetTencentCaptchaConfig(ctx context.Context) TencentCaptchaConfig {
	config, err := s.GetHumanVerificationConfig(ctx)
	if err != nil {
		return TencentCaptchaConfig{}
	}
	return config.Tencent
}

const (
	HumanVerificationProviderNone      = "none"
	HumanVerificationProviderTurnstile = "turnstile"
	HumanVerificationProviderRecaptcha = "recaptcha"
	HumanVerificationProviderCap       = "cap"
	HumanVerificationProviderTencent   = "tencent"
	HumanVerificationProviderAliyun    = "aliyun"
	HumanVerificationProviderLocal     = "local"
	HumanVerificationProviderInvalid   = "invalid"
)

var HumanVerificationSettingKeys = []string{
	domain.SettingKeyTurnstileEnabled,
	domain.SettingKeyTurnstileSecretKey,
	domain.SettingKeyRecaptchaEnabled,
	domain.SettingKeyRecaptchaSecretKey,
	domain.SettingKeyCapEnabled,
	domain.SettingKeyCapAPIEndpoint,
	domain.SettingKeyCapSecretKey,
	domain.SettingKeyTencentCaptchaEnabled,
	domain.SettingKeyTencentCaptchaAppID,
	domain.SettingKeyTencentCaptchaAppSecretKey,
	domain.SettingKeyTencentCaptchaCloudSecretID,
	domain.SettingKeyTencentCaptchaCloudSecretKey,
	domain.SettingKeyTencentCaptchaRegion,
	domain.SettingKeyAliyunCaptchaEnabled,
	domain.SettingKeyAliyunCaptchaAccessKeyID,
	domain.SettingKeyAliyunCaptchaAccessKeySecret,
	domain.SettingKeyAliyunCaptchaSceneID,
	domain.SettingKeyAliyunCaptchaPrefix,
	domain.SettingKeyAliyunCaptchaRegion,
	domain.SettingKeyLocalCaptchaEnabled,
}

// GetHumanVerificationConfig reads provider selection and active credentials in
// one repository call. Dirty multi-provider state fails closed as "invalid".
func (s *SettingService) GetHumanVerificationConfig(ctx context.Context) (HumanVerificationConfig, error) {
	if s == nil || s.settingRepo == nil {
		return HumanVerificationConfig{}, fmt.Errorf("human verification settings repository is not configured")
	}
	values, err := s.settingRepo.GetMultiple(ctx, HumanVerificationSettingKeys)
	if err != nil {
		return HumanVerificationConfig{}, fmt.Errorf("get human verification settings: %w", err)
	}

	providers := make([]string, 0, 6)
	if values[domain.SettingKeyTurnstileEnabled] == "true" {
		providers = append(providers, HumanVerificationProviderTurnstile)
	}
	if values[domain.SettingKeyRecaptchaEnabled] == "true" {
		providers = append(providers, HumanVerificationProviderRecaptcha)
	}
	if values[domain.SettingKeyCapEnabled] == "true" {
		providers = append(providers, HumanVerificationProviderCap)
	}
	if values[domain.SettingKeyTencentCaptchaEnabled] == "true" {
		providers = append(providers, HumanVerificationProviderTencent)
	}
	if values[domain.SettingKeyAliyunCaptchaEnabled] == "true" {
		providers = append(providers, HumanVerificationProviderAliyun)
	}
	if values[domain.SettingKeyLocalCaptchaEnabled] == "true" {
		providers = append(providers, HumanVerificationProviderLocal)
	}

	provider := HumanVerificationProviderNone
	switch {
	case len(providers) == 1:
		provider = providers[0]
	case len(providers) == 2 && providers[0] == HumanVerificationProviderTurnstile && providers[1] == HumanVerificationProviderLocal:
		// Older releases allowed this combination and always preferred
		// Turnstile. Preserve read compatibility until the next admin save.
		provider = HumanVerificationProviderTurnstile
	case len(providers) > 1:
		provider = HumanVerificationProviderInvalid
	}

	return HumanVerificationConfig{
		Provider:           provider,
		TurnstileSecretKey: strings.TrimSpace(values[domain.SettingKeyTurnstileSecretKey]),
		RecaptchaSecretKey: strings.TrimSpace(values[domain.SettingKeyRecaptchaSecretKey]),
		CapAPIEndpoint:     strings.TrimRight(strings.TrimSpace(values[domain.SettingKeyCapAPIEndpoint]), "/"),
		CapSecretKey:       strings.TrimSpace(values[domain.SettingKeyCapSecretKey]),
		Tencent: TencentCaptchaConfig{
			Enabled:        values[domain.SettingKeyTencentCaptchaEnabled] == "true",
			AppID:          strings.TrimSpace(values[domain.SettingKeyTencentCaptchaAppID]),
			AppSecretKey:   strings.TrimSpace(values[domain.SettingKeyTencentCaptchaAppSecretKey]),
			CloudSecretID:  strings.TrimSpace(values[domain.SettingKeyTencentCaptchaCloudSecretID]),
			CloudSecretKey: strings.TrimSpace(values[domain.SettingKeyTencentCaptchaCloudSecretKey]),
			Region:         NormalizeTencentCaptchaRegion(values[domain.SettingKeyTencentCaptchaRegion]),
		},
		Aliyun: AliyunCaptchaConfig{
			Enabled:         values[domain.SettingKeyAliyunCaptchaEnabled] == "true",
			AccessKeyID:     strings.TrimSpace(values[domain.SettingKeyAliyunCaptchaAccessKeyID]),
			AccessKeySecret: strings.TrimSpace(values[domain.SettingKeyAliyunCaptchaAccessKeySecret]),
			SceneID:         strings.TrimSpace(values[domain.SettingKeyAliyunCaptchaSceneID]),
			Prefix:          strings.TrimSpace(values[domain.SettingKeyAliyunCaptchaPrefix]),
			Region:          NormalizeAliyunCaptchaRegion(values[domain.SettingKeyAliyunCaptchaRegion]),
		},
	}, nil
}

// GetHumanVerificationProvider 返回当前唯一启用的人机验证渠道。
// 数据库中若出现多个启用项则返回 invalid，让认证链路 fail-close。
func (s *SettingService) GetHumanVerificationProvider(ctx context.Context) string {
	config, err := s.GetHumanVerificationConfig(ctx)
	if err != nil {
		return HumanVerificationProviderInvalid
	}
	return config.Provider
}

// IsIdentityPatchEnabled 检查是否启用身份补丁（Claude -> Gemini systemInstruction 注入）
func (s *SettingService) IsIdentityPatchEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyEnableIdentityPatch)
	if err != nil {
		// 默认开启，保持兼容
		return true
	}
	return value == "true"
}

// GetIdentityPatchPrompt 获取自定义身份补丁提示词（为空表示使用内置默认模板）
func (s *SettingService) GetIdentityPatchPrompt(ctx context.Context) string {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyIdentityPatchPrompt)
	if err != nil {
		return ""
	}
	return value
}

// GenerateAdminAPIKey 生成新的管理员 API Key
func (s *SettingService) GenerateAdminAPIKey(ctx context.Context) (string, error) {
	// 生成 32 字节随机数 = 64 位十六进制字符
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate random bytes: %w", err)
	}

	key := AdminAPIKeyPrefix + hex.EncodeToString(bytes)

	// 存储到 settings 表
	if err := s.settingRepo.Set(ctx, domain.SettingKeyAdminAPIKey, key); err != nil {
		return "", fmt.Errorf("save admin api key: %w", err)
	}

	return key, nil
}

// GetAdminAPIKeyStatus 获取管理员 API Key 状态
// 返回脱敏的 key、是否存在、错误
func (s *SettingService) GetAdminAPIKeyStatus(ctx context.Context) (maskedKey string, exists bool, err error) {
	key, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAdminAPIKey)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return "", false, nil
		}
		return "", false, err
	}
	if key == "" {
		return "", false, nil
	}

	// 脱敏：显示前 10 位和后 4 位
	if len(key) > 14 {
		maskedKey = key[:10] + "..." + key[len(key)-4:]
	} else {
		maskedKey = key
	}

	return maskedKey, true, nil
}

// GetAdminAPIKey 获取完整的管理员 API Key（仅供内部验证使用）
// 如果未配置返回空字符串和 nil 错误，只有数据库错误时才返回 error
func (s *SettingService) GetAdminAPIKey(ctx context.Context) (string, error) {
	key, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAdminAPIKey)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return "", nil // 未配置，返回空字符串
		}
		return "", err // 数据库错误
	}
	return key, nil
}

// DeleteAdminAPIKey 删除管理员 API Key
func (s *SettingService) DeleteAdminAPIKey(ctx context.Context) error {
	return s.settingRepo.Delete(ctx, domain.SettingKeyAdminAPIKey)
}

// IsModelFallbackEnabled 检查是否启用模型兜底机制
func (s *SettingService) IsModelFallbackEnabled(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyEnableModelFallback)
	if err != nil {
		return false // Default: disabled
	}
	return value == "true"
}

// GetFallbackModel 获取指定平台的兜底模型
func (s *SettingService) GetFallbackModel(ctx context.Context, platform string) string {
	var key string
	var defaultModel string

	switch platform {
	case domain.PlatformAnthropic:
		key = domain.SettingKeyFallbackModelAnthropic
		defaultModel = "claude-3-5-sonnet-20241022"
	case domain.PlatformOpenAI:
		key = domain.SettingKeyFallbackModelOpenAI
		defaultModel = "gpt-4o"
	case domain.PlatformGemini:
		key = domain.SettingKeyFallbackModelGemini
		defaultModel = "gemini-2.5-pro"
	case domain.PlatformAntigravity:
		key = domain.SettingKeyFallbackModelAntigravity
		defaultModel = "gemini-2.5-pro"
	default:
		return ""
	}

	value, err := s.settingRepo.GetValue(ctx, key)
	if err != nil || value == "" {
		return defaultModel
	}
	return value
}

// GetOverloadCooldownSettings 获取529过载冷却配置
func (s *SettingService) GetOverloadCooldownSettings(ctx context.Context) (*OverloadCooldownSettings, error) {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyOverloadCooldownSettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return DefaultOverloadCooldownSettings(), nil
		}
		return nil, fmt.Errorf("get overload cooldown settings: %w", err)
	}
	if value == "" {
		return DefaultOverloadCooldownSettings(), nil
	}

	var settings OverloadCooldownSettings
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return DefaultOverloadCooldownSettings(), nil
	}

	// 修正配置值范围
	if settings.CooldownMinutes < 1 {
		settings.CooldownMinutes = 1
	}
	if settings.CooldownMinutes > 120 {
		settings.CooldownMinutes = 120
	}

	return &settings, nil
}

// SetOverloadCooldownSettings 设置529过载冷却配置
func (s *SettingService) SetOverloadCooldownSettings(ctx context.Context, settings *OverloadCooldownSettings) error {
	if settings == nil {
		return fmt.Errorf("settings cannot be nil")
	}

	// 禁用时修正为合法值即可，不拒绝请求
	if settings.CooldownMinutes < 1 || settings.CooldownMinutes > 120 {
		if settings.Enabled {
			return fmt.Errorf("cooldown_minutes must be between 1-120")
		}
		settings.CooldownMinutes = 10 // 禁用状态下归一化为默认值
	}

	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal overload cooldown settings: %w", err)
	}

	return s.settingRepo.Set(ctx, domain.SettingKeyOverloadCooldownSettings, string(data))
}

// GetRateLimit429CooldownSettings 获取429默认回避配置
func (s *SettingService) GetRateLimit429CooldownSettings(ctx context.Context) (*RateLimit429CooldownSettings, error) {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyRateLimit429CooldownSettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return DefaultRateLimit429CooldownSettings(), nil
		}
		return nil, fmt.Errorf("get 429 cooldown settings: %w", err)
	}
	if value == "" {
		return DefaultRateLimit429CooldownSettings(), nil
	}

	var settings RateLimit429CooldownSettings
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return DefaultRateLimit429CooldownSettings(), nil
	}

	if settings.CooldownSeconds < 1 {
		settings.CooldownSeconds = 1
	}
	if settings.CooldownSeconds > 7200 {
		settings.CooldownSeconds = 7200
	}
	if settings.AutoDisableThreshold < 1 || settings.AutoDisableThreshold > 100 {
		settings.AutoDisableThreshold = DefaultRateLimit429CooldownSettings().AutoDisableThreshold
	}

	return &settings, nil
}

// SetRateLimit429CooldownSettings 设置429默认回避配置
func (s *SettingService) SetRateLimit429CooldownSettings(ctx context.Context, settings *RateLimit429CooldownSettings) error {
	if settings == nil {
		return fmt.Errorf("settings cannot be nil")
	}

	if settings.CooldownSeconds < 1 || settings.CooldownSeconds > 7200 {
		if settings.Enabled {
			return fmt.Errorf("cooldown_seconds must be between 1-7200")
		}
		settings.CooldownSeconds = 5
	}
	if settings.AutoDisableThreshold < 1 || settings.AutoDisableThreshold > 100 {
		if settings.AutoDisableEnabled {
			return fmt.Errorf("auto_disable_threshold must be between 1-100")
		}
		settings.AutoDisableThreshold = DefaultRateLimit429CooldownSettings().AutoDisableThreshold
	}

	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal 429 cooldown settings: %w", err)
	}

	return s.settingRepo.Set(ctx, domain.SettingKeyRateLimit429CooldownSettings, string(data))
}

func (s *SettingService) GetOpenAIImagesOAuthUnavailableCooldownSettings(ctx context.Context) (*OpenAIImagesOAuthUnavailableCooldownSettings, error) {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyOpenAIImagesOAuthUnavailableCooldownSettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return DefaultOpenAIImagesOAuthUnavailableCooldownSettings(), nil
		}
		return nil, fmt.Errorf("get OpenAI images OAuth unavailable cooldown settings: %w", err)
	}
	if value == "" {
		return DefaultOpenAIImagesOAuthUnavailableCooldownSettings(), nil
	}
	var settings OpenAIImagesOAuthUnavailableCooldownSettings
	if err := json.Unmarshal([]byte(value), &settings); err != nil ||
		settings.CooldownMinutes <= 0 || settings.CooldownMinutes > OpenAIImagesOAuthUnavailableMaxCooldownMinutes {
		return DefaultOpenAIImagesOAuthUnavailableCooldownSettings(), nil
	}
	return &settings, nil
}

func (s *SettingService) SetOpenAIImagesOAuthUnavailableCooldownSettings(ctx context.Context, settings *OpenAIImagesOAuthUnavailableCooldownSettings) error {
	if settings == nil {
		return fmt.Errorf("settings cannot be nil")
	}
	if settings.CooldownMinutes <= 0 || settings.CooldownMinutes > OpenAIImagesOAuthUnavailableMaxCooldownMinutes {
		return fmt.Errorf("cooldown_minutes must be between 1-%d", OpenAIImagesOAuthUnavailableMaxCooldownMinutes)
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal OpenAI images OAuth unavailable cooldown settings: %w", err)
	}
	return s.settingRepo.Set(ctx, domain.SettingKeyOpenAIImagesOAuthUnavailableCooldownSettings, string(data))
}

func (s *SettingService) GetOAuth401CleanupSettings(ctx context.Context) (*OAuth401CleanupSettings, error) {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyOAuth401CleanupSettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return DefaultOAuth401CleanupSettings(), nil
		}
		return nil, fmt.Errorf("get OAuth 401 cleanup settings: %w", err)
	}
	if strings.TrimSpace(value) == "" {
		return DefaultOAuth401CleanupSettings(), nil
	}
	var settings OAuth401CleanupSettings
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return DefaultOAuth401CleanupSettings(), nil
	}
	return &settings, nil
}

func (s *SettingService) SetOAuth401CleanupSettings(ctx context.Context, settings *OAuth401CleanupSettings) error {
	if settings == nil {
		return fmt.Errorf("settings cannot be nil")
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal OAuth 401 cleanup settings: %w", err)
	}
	return s.settingRepo.Set(ctx, domain.SettingKeyOAuth401CleanupSettings, string(data))
}

// LoadGlobalTempUnschedulableSetting loads the global temporary scheduling pause switch.
func (s *SettingService) LoadGlobalTempUnschedulableSetting(ctx context.Context) error {
	if s == nil || s.settingRepo == nil {
		return nil
	}

	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyGlobalTempUnschedulableEnabled)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			s.globalTempUnschedulableEnabled.Store(true)
			s.globalTempUnschedulableLoaded.Store(time.Now().UnixNano())
			return nil
		}
		return fmt.Errorf("get global temp unschedulable setting: %w", err)
	}

	s.globalTempUnschedulableEnabled.Store(value != "false")
	s.globalTempUnschedulableLoaded.Store(time.Now().UnixNano())
	return nil
}

// GetGlobalTempUnschedulableSettings returns the global temporary scheduling pause switch.
func (s *SettingService) GetGlobalTempUnschedulableSettings(ctx context.Context) (*GlobalTempUnschedulableSettings, error) {
	if err := s.LoadGlobalTempUnschedulableSetting(ctx); err != nil {
		return nil, err
	}
	return &GlobalTempUnschedulableSettings{Enabled: s.IsGlobalTempUnschedulableEnabled(ctx)}, nil
}

// SetGlobalTempUnschedulableSettings persists and publishes the global switch.
func (s *SettingService) SetGlobalTempUnschedulableSettings(ctx context.Context, settings *GlobalTempUnschedulableSettings) error {
	if settings == nil {
		return fmt.Errorf("settings cannot be nil")
	}
	if err := s.settingRepo.Set(ctx, domain.SettingKeyGlobalTempUnschedulableEnabled, strconv.FormatBool(settings.Enabled)); err != nil {
		return fmt.Errorf("set global temp unschedulable setting: %w", err)
	}
	s.globalTempUnschedulableEnabled.Store(settings.Enabled)
	s.globalTempUnschedulableLoaded.Store(time.Now().UnixNano())
	return nil
}

// IsGlobalTempUnschedulableEnabled is a bounded runtime policy check.
func (s *SettingService) IsGlobalTempUnschedulableEnabled(ctx context.Context) bool {
	if s == nil {
		return true
	}
	now := time.Now()
	loadedAt := s.globalTempUnschedulableLoaded.Load()
	if loadedAt == 0 || now.Sub(time.Unix(0, loadedAt)) >= GlobalTempUnschedulableRefreshInterval {
		_, _, _ = s.globalTempUnschedulableSF.Do("refresh", func() (any, error) {
			err := s.LoadGlobalTempUnschedulableSetting(ctx)
			if err != nil {
				s.globalTempUnschedulableLoaded.Store(time.Now().UnixNano())
			}
			return nil, err
		})
	}
	return s.globalTempUnschedulableEnabled.Load()
}

// LoadStreamModePerformanceSetting loads the event-boundary SSE flush switch.
func (s *SettingService) LoadStreamModePerformanceSetting(ctx context.Context) error {
	if s == nil || s.settingRepo == nil {
		return nil
	}

	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyStreamModePerformanceEnabled)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			s.streamModePerformanceEnabled.Store(false)
			s.streamModePerformanceLoaded.Store(time.Now().UnixNano())
			return nil
		}
		return fmt.Errorf("get stream mode performance setting: %w", err)
	}

	s.streamModePerformanceEnabled.Store(value == "true")
	s.streamModePerformanceLoaded.Store(time.Now().UnixNano())
	return nil
}

// IsStreamModePerformanceEnabled returns the cached switch without a DB read per stream.
func (s *SettingService) IsStreamModePerformanceEnabled(ctx context.Context) bool {
	if s == nil {
		return false
	}
	now := time.Now()
	loadedAt := s.streamModePerformanceLoaded.Load()
	if loadedAt == 0 || now.Sub(time.Unix(0, loadedAt)) >= streamModePerformanceRefreshInterval {
		_, _, _ = s.streamModePerformanceSF.Do("refresh", func() (any, error) {
			err := s.LoadStreamModePerformanceSetting(ctx)
			if err != nil {
				s.streamModePerformanceLoaded.Store(time.Now().UnixNano())
			}
			return nil, err
		})
	}
	return s.streamModePerformanceEnabled.Load()
}

// GetStreamTimeoutSettings 获取流超时处理配置
func (s *SettingService) GetStreamTimeoutSettings(ctx context.Context) (*StreamTimeoutSettings, error) {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyStreamTimeoutSettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return s.defaultStreamTimeoutSettings(), nil
		}
		return nil, fmt.Errorf("get stream timeout settings: %w", err)
	}
	if value == "" {
		return s.defaultStreamTimeoutSettings(), nil
	}

	settings := *s.defaultStreamTimeoutSettings()
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return s.defaultStreamTimeoutSettings(), nil
	}

	// 验证并修正配置值
	if settings.ResponseHeaderTimeoutSeconds < MinStreamResponseHeaderTimeoutSeconds ||
		settings.ResponseHeaderTimeoutSeconds > MaxStreamResponseHeaderTimeoutSeconds {
		settings.ResponseHeaderTimeoutSeconds = DefaultStreamResponseHeaderTimeoutSeconds
	}
	if settings.TempUnschedMinutes < 1 {
		settings.TempUnschedMinutes = 1
	}
	if settings.TempUnschedMinutes > 60 {
		settings.TempUnschedMinutes = 60
	}
	if settings.ThresholdCount < 1 {
		settings.ThresholdCount = 1
	}
	if settings.ThresholdCount > 10 {
		settings.ThresholdCount = 10
	}
	if settings.ThresholdWindowMinutes < 1 {
		settings.ThresholdWindowMinutes = 1
	}
	if settings.ThresholdWindowMinutes > 60 {
		settings.ThresholdWindowMinutes = 60
	}
	if settings.OpenAIFirstOutputTimeoutSeconds < 0 ||
		settings.OpenAIFirstOutputTimeoutSeconds > MaxOpenAIFirstOutputTimeoutSeconds ||
		(settings.OpenAIFirstOutputTimeoutSeconds > 0 && settings.OpenAIFirstOutputTimeoutSeconds < MinOpenAIFirstOutputTimeoutSeconds) {
		settings.OpenAIFirstOutputTimeoutSeconds = DefaultOpenAIFirstOutputTimeoutSeconds
	}
	if settings.OpenAIHighEffortFirstOutputTimeoutSeconds < 0 ||
		settings.OpenAIHighEffortFirstOutputTimeoutSeconds > MaxOpenAIHighEffortFirstOutputSeconds ||
		(settings.OpenAIHighEffortFirstOutputTimeoutSeconds > 0 && settings.OpenAIHighEffortFirstOutputTimeoutSeconds < MinOpenAIFirstOutputTimeoutSeconds) {
		settings.OpenAIHighEffortFirstOutputTimeoutSeconds = DefaultOpenAIHighEffortFirstOutputSeconds
	}
	if settings.StreamKeepaliveIntervalSeconds < 0 ||
		(settings.StreamKeepaliveIntervalSeconds > 0 && (settings.StreamKeepaliveIntervalSeconds < MinStreamKeepaliveIntervalSeconds || settings.StreamKeepaliveIntervalSeconds > MaxStreamKeepaliveIntervalSeconds)) {
		settings.StreamKeepaliveIntervalSeconds = DefaultStreamKeepaliveIntervalSeconds
	}

	// 验证 action
	switch settings.Action {
	case StreamTimeoutActionTempUnsched, StreamTimeoutActionError, StreamTimeoutActionNone:
		// valid
	default:
		settings.Action = StreamTimeoutActionTempUnsched
	}

	return &settings, nil
}

func (s *SettingService) defaultStreamTimeoutSettings() *StreamTimeoutSettings {
	settings := DefaultStreamTimeoutSettings()
	if s == nil || s.cfg == nil {
		return settings
	}
	settings.OpenAIFirstOutputTimeoutSeconds = s.cfg.Gateway.OpenAIFirstOutputTimeoutSeconds
	settings.OpenAIHighEffortFirstOutputTimeoutSeconds = s.cfg.Gateway.OpenAIHighEffortFirstOutputTimeoutSeconds
	settings.StreamKeepaliveIntervalSeconds = s.cfg.Gateway.StreamKeepaliveInterval
	return settings
}

// OpenAIStreamRuntimeSettings returns one coherent, cached snapshot for a
// request. Persisted admin values take precedence over process configuration.
func (s *SettingService) OpenAIStreamRuntimeSettings(ctx context.Context) OpenAIStreamRuntimeSettings {
	if s == nil {
		return OpenAIStreamRuntimeSettings{
			FirstOutputTimeoutSeconds:    DefaultOpenAIFirstOutputTimeoutSeconds,
			HighEffortFirstOutputSeconds: DefaultOpenAIHighEffortFirstOutputSeconds,
			KeepaliveIntervalSeconds:     DefaultStreamKeepaliveIntervalSeconds,
		}
	}
	if s.settingRepo != nil {
		s.refreshStreamResponseHeaderTimeoutCache()
	}
	if cached := s.openAIStreamRuntimeSettings.Load(); cached != nil {
		return *cached
	}
	defaults := s.defaultStreamTimeoutSettings()
	return OpenAIStreamRuntimeSettings{
		FirstOutputTimeoutSeconds:    defaults.OpenAIFirstOutputTimeoutSeconds,
		HighEffortFirstOutputSeconds: defaults.OpenAIHighEffortFirstOutputTimeoutSeconds,
		KeepaliveIntervalSeconds:     defaults.StreamKeepaliveIntervalSeconds,
	}
}

// refreshStreamResponseHeaderTimeoutCache 刷新 LLM 流响应头超时的运行时配置。
// 热路径使用进程内缓存，后台保存设置时会立即刷新；多实例最多 10 秒收敛。
func (s *SettingService) refreshStreamResponseHeaderTimeoutCache() {
	if s == nil || s.settingRepo == nil {
		return
	}

	now := time.Now()
	loadedAt := s.streamResponseHeaderTimeoutLoaded.Load()
	if loadedAt != 0 && now.Sub(time.Unix(0, loadedAt)) < streamResponseHeaderTimeoutRefreshInterval {
		return
	}
	if !s.streamResponseHeaderTimeoutRefreshInFlight.CompareAndSwap(false, true) {
		return
	}
	revision := s.streamResponseHeaderTimeoutRevision.Load()
	go func() {
		defer s.streamResponseHeaderTimeoutRefreshInFlight.Store(false)
		_, _, _ = s.streamResponseHeaderTimeoutSF.Do("refresh", func() (any, error) {
			ctx, cancel := context.WithTimeout(context.Background(), streamResponseHeaderTimeoutDBTimeout)
			defer cancel()

			settings, err := s.GetStreamTimeoutSettings(ctx)
			if err != nil {
				s.streamResponseHeaderTimeoutLoaded.Store(time.Now().UnixNano())
				return nil, err
			}
			// An administrator update that completed while this read was in flight
			// is newer than this snapshot. Do not overwrite that immediate cache.
			if s.streamResponseHeaderTimeoutRevision.Load() == revision {
				s.cacheStreamResponseHeaderTimeout(settings)
			}
			return nil, nil
		})
	}()
}

// IsStreamResponseHeaderTimeoutDegradationEnabled 返回是否启用 LLM 流响应头超时降级。
func (s *SettingService) IsStreamResponseHeaderTimeoutDegradationEnabled() bool {
	if s == nil || s.settingRepo == nil {
		return true
	}
	s.refreshStreamResponseHeaderTimeoutCache()
	return s.streamResponseHeaderTimeoutDegradationEnabled.Load()
}

// GetStreamResponseHeaderTimeoutSeconds 返回 LLM 流请求等待上游响应头的运行时超时。
func (s *SettingService) GetStreamResponseHeaderTimeoutSeconds() int {
	if s == nil || s.settingRepo == nil {
		return DefaultStreamResponseHeaderTimeoutSeconds
	}
	s.refreshStreamResponseHeaderTimeoutCache()

	value := int(s.streamResponseHeaderTimeoutSeconds.Load())
	if value < MinStreamResponseHeaderTimeoutSeconds || value > MaxStreamResponseHeaderTimeoutSeconds {
		return DefaultStreamResponseHeaderTimeoutSeconds
	}
	return value
}

func (s *SettingService) cacheStreamResponseHeaderTimeout(settings *StreamTimeoutSettings) {
	if settings == nil {
		settings = s.defaultStreamTimeoutSettings()
	}
	seconds := settings.ResponseHeaderTimeoutSeconds
	if seconds < MinStreamResponseHeaderTimeoutSeconds || seconds > MaxStreamResponseHeaderTimeoutSeconds {
		seconds = DefaultStreamResponseHeaderTimeoutSeconds
	}
	s.streamResponseHeaderTimeoutDegradationEnabled.Store(settings.ResponseHeaderTimeoutDegradationEnabled)
	s.streamResponseHeaderTimeoutSeconds.Store(int64(seconds))
	s.cacheStreamTimeoutRuntime(settings)
	s.streamResponseHeaderTimeoutLoaded.Store(time.Now().UnixNano())
}

func (s *SettingService) cacheStreamTimeoutRuntime(settings *StreamTimeoutSettings) {
	if s == nil || settings == nil {
		return
	}
	s.openAIStreamRuntimeSettings.Store(&OpenAIStreamRuntimeSettings{
		FirstOutputTimeoutSeconds:    settings.OpenAIFirstOutputTimeoutSeconds,
		HighEffortFirstOutputSeconds: settings.OpenAIHighEffortFirstOutputTimeoutSeconds,
		KeepaliveIntervalSeconds:     settings.StreamKeepaliveIntervalSeconds,
	})
}

// IsUngroupedKeySchedulingAllowed 查询是否允许未分组 Key 调度
func (s *SettingService) IsUngroupedKeySchedulingAllowed(ctx context.Context) bool {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAllowUngroupedKeyScheduling)
	if err != nil {
		return false // fail-closed: 查询失败时默认不允许
	}
	return value == "true"
}

// GetRectifierSettings 获取请求整流器配置
func (s *SettingService) GetRectifierSettings(ctx context.Context) (*RectifierSettings, error) {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyRectifierSettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return DefaultRectifierSettings(), nil
		}
		return nil, fmt.Errorf("get rectifier settings: %w", err)
	}
	if value == "" {
		return DefaultRectifierSettings(), nil
	}

	var settings RectifierSettings
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return DefaultRectifierSettings(), nil
	}

	return &settings, nil
}

// SetRectifierSettings 设置请求整流器配置
func (s *SettingService) SetRectifierSettings(ctx context.Context, settings *RectifierSettings) error {
	if settings == nil {
		return fmt.Errorf("settings cannot be nil")
	}

	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal rectifier settings: %w", err)
	}

	if err := s.settingRepo.Set(ctx, domain.SettingKeyRectifierSettings, string(data)); err != nil {
		return err
	}

	// Publish the new mode immediately. Incrementing the revision first prevents an
	// older in-flight refresh from overwriting the value that was just persisted.
	s.thinkingDisplayModeRevision.Add(1)
	s.thinkingDisplayModeSF.Forget("refresh")
	s.thinkingDisplayModeCache.Store(resolveThinkingDisplayMode(settings))
	s.thinkingDisplayModeLoaded.Store(time.Now().UnixNano())
	return nil
}

// IsSignatureRectifierEnabled 判断签名整流是否启用（总开关 && 签名子开关）
func (s *SettingService) IsSignatureRectifierEnabled(ctx context.Context) bool {
	settings, err := s.GetRectifierSettings(ctx)
	if err != nil {
		return true // fail-open: 查询失败时默认启用
	}
	return settings.Enabled && settings.ThinkingSignatureEnabled
}

// IsBudgetRectifierEnabled 判断 Budget 整流是否启用（总开关 && Budget 子开关）
func (s *SettingService) IsBudgetRectifierEnabled(ctx context.Context) bool {
	settings, err := s.GetRectifierSettings(ctx)
	if err != nil {
		return true // fail-open: 查询失败时默认启用
	}
	return settings.Enabled && settings.ThinkingBudgetEnabled
}

func resolveThinkingDisplayMode(settings *RectifierSettings) string {
	if settings == nil || !settings.Enabled {
		return ThinkingDisplayModeOff
	}
	switch settings.ThinkingDisplayMode {
	case ThinkingDisplayModeOff, ThinkingDisplayModeDisplayOnly, ThinkingDisplayModeForce:
		return settings.ThinkingDisplayMode
	default:
		return ThinkingDisplayModeDisplayOnly
	}
}

func (s *SettingService) refreshThinkingDisplayMode(ctx context.Context) error {
	revision := s.thinkingDisplayModeRevision.Load()
	settings, err := s.GetRectifierSettings(ctx)
	if err != nil {
		if s.thinkingDisplayModeRevision.Load() == revision {
			// Never keep a potentially costly force mode when the source of truth
			// cannot be refreshed.
			s.thinkingDisplayModeCache.Store(ThinkingDisplayModeDisplayOnly)
			s.thinkingDisplayModeLoaded.Store(time.Now().UnixNano())
		}
		return err
	}
	if s.thinkingDisplayModeRevision.Load() != revision {
		return nil
	}
	s.thinkingDisplayModeCache.Store(resolveThinkingDisplayMode(settings))
	s.thinkingDisplayModeLoaded.Store(time.Now().UnixNano())
	return nil
}

// GetThinkingDisplayMode returns the cached summary mode. The gateway invokes this
// on its request hot path, so repository reads are bounded to one refresh per interval.
func (s *SettingService) GetThinkingDisplayMode(ctx context.Context) string {
	if s == nil || s.settingRepo == nil {
		return ThinkingDisplayModeOff
	}
	now := time.Now()
	loadedAt := s.thinkingDisplayModeLoaded.Load()
	if loadedAt == 0 || now.Sub(time.Unix(0, loadedAt)) >= ThinkingDisplayModeRefreshInterval {
		_, _, _ = s.thinkingDisplayModeSF.Do("refresh", func() (any, error) {
			return nil, s.refreshThinkingDisplayMode(ctx)
		})
	}
	mode, _ := s.thinkingDisplayModeCache.Load().(string)
	if mode == "" {
		return ThinkingDisplayModeDisplayOnly
	}
	return mode
}

// GetBetaPolicySettings 获取 Beta 策略配置
func (s *SettingService) GetBetaPolicySettings(ctx context.Context) (*BetaPolicySettings, error) {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyBetaPolicySettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return DefaultBetaPolicySettings(), nil
		}
		return nil, fmt.Errorf("get beta policy settings: %w", err)
	}
	if value == "" {
		return DefaultBetaPolicySettings(), nil
	}

	var settings BetaPolicySettings
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return DefaultBetaPolicySettings(), nil
	}

	return &settings, nil
}

// SetBetaPolicySettings 设置 Beta 策略配置
func (s *SettingService) SetBetaPolicySettings(ctx context.Context, settings *BetaPolicySettings) error {
	if settings == nil {
		return fmt.Errorf("settings cannot be nil")
	}

	validActions := map[string]bool{
		BetaPolicyActionPass: true, BetaPolicyActionFilter: true, BetaPolicyActionBlock: true,
	}
	validScopes := map[string]bool{
		BetaPolicyScopeAll: true, BetaPolicyScopeOAuth: true, BetaPolicyScopeAPIKey: true, BetaPolicyScopeBedrock: true,
	}

	for i, rule := range settings.Rules {
		if rule.BetaToken == "" {
			return fmt.Errorf("rule[%d]: beta_token cannot be empty", i)
		}
		if !validActions[rule.Action] {
			return fmt.Errorf("rule[%d]: invalid action %q", i, rule.Action)
		}
		if !validScopes[rule.Scope] {
			return fmt.Errorf("rule[%d]: invalid scope %q", i, rule.Scope)
		}
		// Validate model_whitelist patterns
		for j, pattern := range rule.ModelWhitelist {
			trimmed := strings.TrimSpace(pattern)
			if trimmed == "" {
				return fmt.Errorf("rule[%d]: model_whitelist[%d] cannot be empty", i, j)
			}
			settings.Rules[i].ModelWhitelist[j] = trimmed
		}
		// Validate fallback_action
		if rule.FallbackAction != "" && !validActions[rule.FallbackAction] {
			return fmt.Errorf("rule[%d]: invalid fallback_action %q", i, rule.FallbackAction)
		}
	}

	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal beta policy settings: %w", err)
	}

	if err := s.settingRepo.Set(ctx, domain.SettingKeyBetaPolicySettings, string(data)); err != nil {
		return err
	}

	// Publish to this instance at once. The revision bump keeps an older in-flight
	// refresh from overwriting what was just persisted. The published value is a
	// decoded copy, so it never aliases the caller's struct.
	published := DefaultBetaPolicySettings()
	var decoded BetaPolicySettings
	if err := json.Unmarshal(data, &decoded); err == nil {
		published = &decoded
	}
	s.betaPolicyRuntimeMu.Lock()
	s.betaPolicyRuntimeRevision.Add(1)
	s.betaPolicyRuntimeCache.Store(published)
	s.betaPolicyRuntimeLoaded.Store(time.Now().UnixNano())
	s.betaPolicyRuntimeMu.Unlock()
	s.betaPolicyRuntimeSF.Forget("refresh")
	return nil
}

// GetBetaPolicyRuntimeSettings returns the beta policy for the gateway request
// path, where it is evaluated on every Anthropic request. Repository reads are
// bounded to one per refresh interval; a change made on another instance becomes
// visible within that interval, and one made on this instance is visible at once.
// When a refresh fails the last loaded policy stays in force, and the error is
// returned only when nothing was ever loaded. The result is shared: callers must
// treat it as read-only.
func (s *SettingService) GetBetaPolicyRuntimeSettings(ctx context.Context) (*BetaPolicySettings, error) {
	if s == nil || s.settingRepo == nil {
		return DefaultBetaPolicySettings(), nil
	}
	loadedAt := s.betaPolicyRuntimeLoaded.Load()
	if loadedAt != 0 && time.Since(time.Unix(0, loadedAt)) < BetaPolicyRuntimeRefreshInterval {
		if cached := s.betaPolicyRuntimeCache.Load(); cached != nil {
			return cached, nil
		}
	}
	_, err, _ := s.betaPolicyRuntimeSF.Do("refresh", func() (any, error) {
		if loaded := s.betaPolicyRuntimeLoaded.Load(); loaded != 0 && time.Since(time.Unix(0, loaded)) < BetaPolicyRuntimeRefreshInterval {
			if s.betaPolicyRuntimeCache.Load() != nil {
				return nil, nil
			}
		}
		return nil, s.refreshBetaPolicyRuntimeSettings(ctx)
	})
	if cached := s.betaPolicyRuntimeCache.Load(); cached != nil {
		return cached, nil
	}
	if err == nil {
		err = errors.New("beta policy settings unavailable")
	}
	return nil, err
}

func (s *SettingService) refreshBetaPolicyRuntimeSettings(ctx context.Context) error {
	revision := s.betaPolicyRuntimeRevision.Load()
	// The refresh is shared by concurrent requests, so one caller's cancellation
	// must not fail it for the others.
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), betaPolicyRuntimeDBTimeout)
	defer cancel()
	settings, err := s.GetBetaPolicySettings(loadCtx)
	s.betaPolicyRuntimeMu.Lock()
	defer s.betaPolicyRuntimeMu.Unlock()
	if s.betaPolicyRuntimeRevision.Load() != revision {
		return nil
	}
	if err != nil {
		if s.betaPolicyRuntimeCache.Load() != nil {
			// Keep the last loaded policy and retry after the interval rather
			// than on every request.
			s.betaPolicyRuntimeLoaded.Store(time.Now().UnixNano())
		}
		return err
	}
	s.betaPolicyRuntimeCache.Store(settings)
	s.betaPolicyRuntimeLoaded.Store(time.Now().UnixNano())
	return nil
}

// GetOpenAIFastPolicySettings 获取 OpenAI fast 策略配置
func (s *SettingService) GetOpenAIFastPolicySettings(ctx context.Context) (*OpenAIFastPolicySettings, error) {
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyOpenAIFastPolicySettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return DefaultOpenAIFastPolicySettings(), nil
		}
		return nil, fmt.Errorf("get openai fast policy settings: %w", err)
	}
	if value == "" {
		return DefaultOpenAIFastPolicySettings(), nil
	}

	var settings OpenAIFastPolicySettings
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		// JSON 损坏时静默 fallback 到默认配置会让策略意外失效（管理员配
		// 置的 block/filter 规则被忽略）。记录 Warn 让运维能在出现异常
		// 行为时定位到 settings 表里的脏数据。
		slog.Warn("failed to unmarshal openai fast policy settings, falling back to defaults",
			"error", err,
			"key", domain.SettingKeyOpenAIFastPolicySettings)
		return DefaultOpenAIFastPolicySettings(), nil
	}

	return &settings, nil
}

// SetOpenAIFastPolicySettings 设置 OpenAI fast 策略配置
func (s *SettingService) SetOpenAIFastPolicySettings(ctx context.Context, settings *OpenAIFastPolicySettings) error {
	if settings == nil {
		return fmt.Errorf("settings cannot be nil")
	}

	validActions := map[string]bool{
		BetaPolicyActionPass: true, BetaPolicyActionFilter: true, BetaPolicyActionBlock: true,
		OpenAIFastPolicyActionForcePriority: true,
	}
	validScopes := map[string]bool{
		BetaPolicyScopeAll: true, BetaPolicyScopeOAuth: true, BetaPolicyScopeAPIKey: true, BetaPolicyScopeBedrock: true,
	}
	validTiers := map[string]bool{
		OpenAIFastTierAny: true, OpenAIFastTierPriority: true, OpenAIFastTierFlex: true,
	}

	for i, rule := range settings.Rules {
		tier := strings.ToLower(strings.TrimSpace(rule.ServiceTier))
		if tier == "" {
			tier = OpenAIFastTierAny
		}
		if !validTiers[tier] {
			return fmt.Errorf("rule[%d]: invalid service_tier %q", i, rule.ServiceTier)
		}
		settings.Rules[i].ServiceTier = tier
		if !validActions[rule.Action] {
			return fmt.Errorf("rule[%d]: invalid action %q", i, rule.Action)
		}
		if !validScopes[rule.Scope] {
			return fmt.Errorf("rule[%d]: invalid scope %q", i, rule.Scope)
		}
		seenUserIDs := make(map[int64]struct{}, len(rule.UserIDs))
		for j, userID := range rule.UserIDs {
			if userID <= 0 {
				return fmt.Errorf("rule[%d]: user_ids[%d] must be positive", i, j)
			}
			if _, exists := seenUserIDs[userID]; exists {
				return fmt.Errorf("rule[%d]: user_ids[%d] duplicates user_id %d", i, j, userID)
			}
			seenUserIDs[userID] = struct{}{}
		}
		for j, pattern := range rule.ModelWhitelist {
			trimmed := strings.TrimSpace(pattern)
			if trimmed == "" {
				return fmt.Errorf("rule[%d]: model_whitelist[%d] cannot be empty", i, j)
			}
			settings.Rules[i].ModelWhitelist[j] = trimmed
		}
		if rule.FallbackAction != "" && !validActions[rule.FallbackAction] {
			return fmt.Errorf("rule[%d]: invalid fallback_action %q", i, rule.FallbackAction)
		}
	}

	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal openai fast policy settings: %w", err)
	}

	return s.settingRepo.Set(ctx, domain.SettingKeyOpenAIFastPolicySettings, string(data))
}

// SetStreamTimeoutSettings 设置流超时处理配置
func (s *SettingService) SetStreamTimeoutSettings(ctx context.Context, settings *StreamTimeoutSettings) error {
	if settings == nil {
		return fmt.Errorf("settings cannot be nil")
	}

	// 验证配置值
	if settings.ResponseHeaderTimeoutSeconds < MinStreamResponseHeaderTimeoutSeconds ||
		settings.ResponseHeaderTimeoutSeconds > MaxStreamResponseHeaderTimeoutSeconds {
		return fmt.Errorf("response_header_timeout_seconds must be between %d-%d", MinStreamResponseHeaderTimeoutSeconds, MaxStreamResponseHeaderTimeoutSeconds)
	}
	if settings.TempUnschedMinutes < 1 || settings.TempUnschedMinutes > 60 {
		return fmt.Errorf("temp_unsched_minutes must be between 1-60")
	}
	if settings.ThresholdCount < 1 || settings.ThresholdCount > 10 {
		return fmt.Errorf("threshold_count must be between 1-10")
	}
	if settings.ThresholdWindowMinutes < 1 || settings.ThresholdWindowMinutes > 60 {
		return fmt.Errorf("threshold_window_minutes must be between 1-60")
	}
	if settings.OpenAIFirstOutputTimeoutSeconds < 0 ||
		settings.OpenAIFirstOutputTimeoutSeconds > MaxOpenAIFirstOutputTimeoutSeconds ||
		(settings.OpenAIFirstOutputTimeoutSeconds > 0 && settings.OpenAIFirstOutputTimeoutSeconds < MinOpenAIFirstOutputTimeoutSeconds) {
		return fmt.Errorf("openai_first_output_timeout_seconds must be 0 or between %d-%d", MinOpenAIFirstOutputTimeoutSeconds, MaxOpenAIFirstOutputTimeoutSeconds)
	}
	if settings.OpenAIHighEffortFirstOutputTimeoutSeconds < 0 ||
		settings.OpenAIHighEffortFirstOutputTimeoutSeconds > MaxOpenAIHighEffortFirstOutputSeconds ||
		(settings.OpenAIHighEffortFirstOutputTimeoutSeconds > 0 && settings.OpenAIHighEffortFirstOutputTimeoutSeconds < MinOpenAIFirstOutputTimeoutSeconds) {
		return fmt.Errorf("openai_high_effort_first_output_timeout_seconds must be 0 or between %d-%d", MinOpenAIFirstOutputTimeoutSeconds, MaxOpenAIHighEffortFirstOutputSeconds)
	}
	if settings.StreamKeepaliveIntervalSeconds < 0 ||
		(settings.StreamKeepaliveIntervalSeconds > 0 && (settings.StreamKeepaliveIntervalSeconds < MinStreamKeepaliveIntervalSeconds || settings.StreamKeepaliveIntervalSeconds > MaxStreamKeepaliveIntervalSeconds)) {
		return fmt.Errorf("stream_keepalive_interval_seconds must be 0 or between %d-%d", MinStreamKeepaliveIntervalSeconds, MaxStreamKeepaliveIntervalSeconds)
	}

	switch settings.Action {
	case StreamTimeoutActionTempUnsched, StreamTimeoutActionError, StreamTimeoutActionNone:
		// valid
	default:
		return fmt.Errorf("invalid action: %s", settings.Action)
	}

	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal stream timeout settings: %w", err)
	}

	if err := s.settingRepo.Set(ctx, domain.SettingKeyStreamTimeoutSettings, string(data)); err != nil {
		return err
	}
	s.streamResponseHeaderTimeoutSF.Forget("refresh")
	s.streamResponseHeaderTimeoutRevision.Add(1)
	s.cacheStreamResponseHeaderTimeout(settings)
	return nil
}

// DefaultPlatformQuotasApplyToAdminCreated reports whether administrator
// created users also receive the global default platform quotas. Any read
// failure keeps the default signup-only behavior.
func (s *SettingService) DefaultPlatformQuotasApplyToAdminCreated(ctx context.Context) bool {
	if s == nil || s.settingRepo == nil {
		return false
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyDefaultPlatformQuotasApplyToAdminCreated)
	if err != nil {
		return false
	}
	return strings.TrimSpace(raw) == "true"
}

// GetDefaultPlatformQuotas 读取系统全局 platform quota JSON key，返回全部允许平台 x 3 window 的设置。
// 永远返回包含全部允许 platform key 的 map（值可能为零值/nil 字段，表示"上层未配置 = 不限制"）。
//
// 使用单个 JSON key（default_platform_quotas），一次 DB roundtrip，消除旧 12-KV 格式的 N+1 问题。
// 容错语义：取值失败或 unmarshal 失败 → 返回补齐全部允许平台 key 的空 map（fail-open，注册不被阻断）。
func (s *SettingService) GetDefaultPlatformQuotas(ctx context.Context) (map[string]*DefaultPlatformQuotaSetting, error) {
	out := make(map[string]*DefaultPlatformQuotaSetting, len(AllowedQuotaPlatforms))
	for _, platform := range AllowedQuotaPlatforms {
		out[platform] = &DefaultPlatformQuotaSetting{}
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyDefaultPlatformQuotas)
	if err != nil || raw == "" {
		return out, nil // 无配置 = 全部不限制
	}
	parsed := map[string]*DefaultPlatformQuotaSetting{}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		slog.Warn("[Setting] unmarshal default_platform_quotas failed (fail-open)", "error", err)
		return out, nil
	}
	for _, platform := range AllowedQuotaPlatforms {
		if v := parsed[platform]; v != nil {
			out[platform] = v
		}
	}
	return out, nil // 补齐全部允许 platform key，保持与旧实现一致的下游契约
}

// GetAuthSourcePlatformQuotas 读取指定 auth source 的 platform quota 覆盖（仅返回有配置的平台，override 语义）。
func (s *SettingService) GetAuthSourcePlatformQuotas(ctx context.Context, source string) map[string]*DefaultPlatformQuotaSetting {
	out := map[string]*DefaultPlatformQuotaSetting{}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyAuthSourcePlatformQuotas(source))
	if err != nil || raw == "" {
		return out // 无 override
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		slog.Warn("[Setting] unmarshal auth source platform quotas failed (fail-open)", "source", source, "error", err)
		return map[string]*DefaultPlatformQuotaSetting{}
	}
	return out // 仅含已配置平台，保持 override 语义
}

// mergePlatformQuotaDefaults 按字段级 patch：src 中非 nil 字段覆盖 dst。
// 区分 nil（"未配置"，保留 dst）vs &0.0（"显式禁用"，覆盖 dst 为 0）
func MergePlatformQuotaDefaults(dst, src *DefaultPlatformQuotaSetting) {
	if src == nil || dst == nil {
		return
	}
	if src.DailyLimitUSD != nil {
		dst.DailyLimitUSD = src.DailyLimitUSD
	}
	if src.WeeklyLimitUSD != nil {
		dst.WeeklyLimitUSD = src.WeeklyLimitUSD
	}
	if src.MonthlyLimitUSD != nil {
		dst.MonthlyLimitUSD = src.MonthlyLimitUSD
	}
}

type HumanVerificationConfig = domain.HumanVerificationConfig
type TencentCaptchaConfig = domain.TencentCaptchaConfig
type AliyunCaptchaConfig = domain.AliyunCaptchaConfig
