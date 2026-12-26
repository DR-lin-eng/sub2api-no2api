package settings

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
)

func parseFrontendURLAllowlist(settings map[string]string, cfg *config.Config) []string {
	if raw, exists := settings[domain.SettingKeyFrontendURLAllowlist]; exists && strings.TrimSpace(raw) != "" {
		parsed, err := parseFrontendURLAllowlistValue(raw)
		if err != nil {
			slog.Warn("invalid persisted frontend_url_allowlist; ignoring persisted value", "error", err)
			return []string{}
		}
		return parsed
	}
	if cfg != nil && len(cfg.Server.FrontendURLAllowlist) > 0 {
		parsed, err := config.NormalizeFrontendURLAllowlist(cfg.Server.FrontendURLAllowlist)
		if err != nil {
			slog.Warn("invalid configured frontend_url_allowlist; ignoring configured value", "error", err)
			return []string{}
		}
		return parsed
	}
	return []string{}
}

func parseFrontendURLAllowlistValue(raw string) ([]string, error) {
	var entries []string
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, fmt.Errorf("parse frontend_url_allowlist: %w", err)
	}
	if entries == nil {
		return nil, fmt.Errorf("parse frontend_url_allowlist: value must be a JSON array")
	}
	return config.NormalizeFrontendURLAllowlist(entries)
}

func (s *SettingService) parseCoreSystemSettings(settings map[string]string) *SystemSettings {
	emailVerifyEnabled := settings[domain.SettingKeyEmailVerifyEnabled] == "true"
	loginAgreementDocuments := parseLoginAgreementDocuments(settings[domain.SettingKeyLoginAgreementDocuments])
	loginAgreementUpdatedAt := strings.TrimSpace(settings[domain.SettingKeyLoginAgreementUpdatedAt])
	if loginAgreementUpdatedAt == "" {
		loginAgreementUpdatedAt = defaultLoginAgreementDate
	}
	clientIPResolutionMode := strings.TrimSpace(settings[domain.SettingKeyClientIPResolutionMode])
	if ip.ValidateResolutionMode(clientIPResolutionMode) != nil {
		clientIPResolutionMode = ip.ResolutionModeAutoCompat
	}
	clientIPTrustedProxies := make([]string, 0)
	if raw := strings.TrimSpace(settings[domain.SettingKeyClientIPTrustedProxies]); raw != "" {
		if err := json.Unmarshal([]byte(raw), &clientIPTrustedProxies); err != nil {
			clientIPTrustedProxies = make([]string, 0)
		}
	}
	frontendURLAllowlist := parseFrontendURLAllowlist(settings, s.cfg)
	result := &SystemSettings{
		FrontendAssets:                         s.parseFrontendAssets(settings),
		FrontendAssetOrigins:                   s.frontendAssetOrigins(),
		RegistrationEnabled:                    settings[domain.SettingKeyRegistrationEnabled] == "true",
		EmailVerifyEnabled:                     emailVerifyEnabled,
		RegistrationEmailSuffixWhitelist:       ParseRegistrationEmailSuffixWhitelist(settings[domain.SettingKeyRegistrationEmailSuffixWhitelist]),
		PromoCodeEnabled:                       settings[domain.SettingKeyPromoCodeEnabled] != "false", // 默认启用
		PasswordResetEnabled:                   emailVerifyEnabled && settings[domain.SettingKeyPasswordResetEnabled] == "true",
		FrontendURL:                            settings[domain.SettingKeyFrontendURL],
		FrontendURLAllowlist:                   frontendURLAllowlist,
		InvitationCodeEnabled:                  settings[domain.SettingKeyInvitationCodeEnabled] == "true",
		TotpEnabled:                            settings[domain.SettingKeyTotpEnabled] == "true",
		PasskeyEnabled:                         s.passkeySettingEnabled(settings),
		SessionBindingEnabled:                  settings[domain.SettingKeySessionBindingEnabled] == "true", // 默认关闭
		StepUpEnabled:                          settings[domain.SettingKeyStepUpEnabled] == "true",         // 默认关闭
		AuditLogRetentionDays:                  ParseAuditLogRetentionDays(settings[domain.SettingKeyAuditLogRetentionDays]),
		LoginAgreementEnabled:                  settings[domain.SettingKeyLoginAgreementEnabled] == "true",
		LoginAgreementMode:                     normalizeLoginAgreementMode(settings[domain.SettingKeyLoginAgreementMode]),
		LoginAgreementUpdatedAt:                loginAgreementUpdatedAt,
		LoginAgreementDocuments:                loginAgreementDocuments,
		SMTPHost:                               settings[domain.SettingKeySMTPHost],
		SMTPUsername:                           settings[domain.SettingKeySMTPUsername],
		SMTPFrom:                               settings[domain.SettingKeySMTPFrom],
		SMTPFromName:                           settings[domain.SettingKeySMTPFromName],
		SMTPUseTLS:                             settings[domain.SettingKeySMTPUseTLS] == "true",
		SMTPPasswordConfigured:                 settings[domain.SettingKeySMTPPassword] != "",
		TurnstileEnabled:                       settings[domain.SettingKeyTurnstileEnabled] == "true",
		TurnstileSiteKey:                       settings[domain.SettingKeyTurnstileSiteKey],
		TurnstileSecretKeyConfigured:           settings[domain.SettingKeyTurnstileSecretKey] != "",
		RecaptchaEnabled:                       settings[domain.SettingKeyRecaptchaEnabled] == "true",
		RecaptchaSiteKey:                       settings[domain.SettingKeyRecaptchaSiteKey],
		RecaptchaSecretKeyConfigured:           settings[domain.SettingKeyRecaptchaSecretKey] != "",
		CapEnabled:                             settings[domain.SettingKeyCapEnabled] == "true",
		CapAPIEndpoint:                         settings[domain.SettingKeyCapAPIEndpoint],
		CapSecretKeyConfigured:                 settings[domain.SettingKeyCapSecretKey] != "",
		TencentCaptchaEnabled:                  settings[domain.SettingKeyTencentCaptchaEnabled] == "true",
		TencentCaptchaAppID:                    settings[domain.SettingKeyTencentCaptchaAppID],
		TencentCaptchaAppSecretKeyConfigured:   settings[domain.SettingKeyTencentCaptchaAppSecretKey] != "",
		TencentCaptchaCloudSecretIDConfigured:  settings[domain.SettingKeyTencentCaptchaCloudSecretID] != "",
		TencentCaptchaCloudSecretKeyConfigured: settings[domain.SettingKeyTencentCaptchaCloudSecretKey] != "",
		TencentCaptchaRegion:                   NormalizeTencentCaptchaRegion(settings[domain.SettingKeyTencentCaptchaRegion]),
		AliyunCaptchaEnabled:                   settings[domain.SettingKeyAliyunCaptchaEnabled] == "true",
		AliyunCaptchaAccessKeyIDConfigured:     settings[domain.SettingKeyAliyunCaptchaAccessKeyID] != "",
		AliyunCaptchaAccessKeySecretConfigured: settings[domain.SettingKeyAliyunCaptchaAccessKeySecret] != "",
		AliyunCaptchaSceneID:                   strings.TrimSpace(settings[domain.SettingKeyAliyunCaptchaSceneID]),
		AliyunCaptchaPrefix:                    strings.TrimSpace(settings[domain.SettingKeyAliyunCaptchaPrefix]),
		AliyunCaptchaRegion:                    NormalizeAliyunCaptchaRegion(settings[domain.SettingKeyAliyunCaptchaRegion]),
		LocalCaptchaEnabled:                    settings[domain.SettingKeyLocalCaptchaEnabled] == "true", // 默认关闭
		APIKeyACLTrustForwardedIP:              clientIPResolutionMode != ip.ResolutionModeDirect,
		ClientIPResolutionMode:                 clientIPResolutionMode,
		ClientIPTrustedProxies:                 clientIPTrustedProxies,
		ClientIPResolutionStatus: ip.ResolutionStatus{
			Mode:                   clientIPResolutionMode,
			CloudflareRangesSource: "embedded",
		},
		SiteName:                     s.getStringOrDefault(settings, domain.SettingKeySiteName, "Sub2API"),
		SiteLogo:                     settings[domain.SettingKeySiteLogo],
		SiteSubtitle:                 s.getStringOrDefault(settings, domain.SettingKeySiteSubtitle, "Subscription to API Conversion Platform"),
		APIBaseURL:                   settings[domain.SettingKeyAPIBaseURL],
		ContactInfo:                  settings[domain.SettingKeyContactInfo],
		DocURL:                       settings[domain.SettingKeyDocURL],
		HomeContent:                  settings[domain.SettingKeyHomeContent],
		CompactHomeEnabled:           settings[domain.SettingKeyCompactHomeEnabled] == "true",
		HideCcsImportButton:          settings[domain.SettingKeyHideCcsImportButton] == "true",
		PurchaseSubscriptionEnabled:  settings[domain.SettingKeyPurchaseSubscriptionEnabled] == "true",
		PurchaseSubscriptionURL:      strings.TrimSpace(settings[domain.SettingKeyPurchaseSubscriptionURL]),
		CustomMenuItems:              settings[domain.SettingKeyCustomMenuItems],
		CustomEndpoints:              settings[domain.SettingKeyCustomEndpoints],
		BackendModeEnabled:           settings[domain.SettingKeyBackendModeEnabled] == "true",
		StreamModePerformanceEnabled: settings[domain.SettingKeyStreamModePerformanceEnabled] == "true",
	}
	result.TableDefaultPageSize, result.TablePageSizeOptions = parseTablePreferences(
		settings[domain.SettingKeyTableDefaultPageSize],
		settings[domain.SettingKeyTablePageSizeOptions],
	)

	// 解析整数类型
	if port, err := strconv.Atoi(settings[domain.SettingKeySMTPPort]); err == nil {
		result.SMTPPort = port
	} else {
		result.SMTPPort = 587
	}

	if concurrency, err := strconv.Atoi(settings[domain.SettingKeyDefaultConcurrency]); err == nil {
		result.DefaultConcurrency = concurrency
	} else {
		result.DefaultConcurrency = s.cfg.Default.UserConcurrency
	}

	if rpm, err := strconv.Atoi(settings[domain.SettingKeyDefaultUserRPMLimit]); err == nil && rpm >= 0 {
		result.DefaultUserRPMLimit = rpm
	}

	// 解析浮点数类型
	if balance, err := strconv.ParseFloat(settings[domain.SettingKeyDefaultBalance], 64); err == nil {
		result.DefaultBalance = balance
	} else {
		result.DefaultBalance = s.cfg.Default.UserBalance
	}
	if rebateRate, err := strconv.ParseFloat(settings[domain.SettingKeyAffiliateRebateRate], 64); err == nil {
		result.AffiliateRebateRate = ClampAffiliateRebateRate(rebateRate)
	} else {
		result.AffiliateRebateRate = AffiliateRebateRateDefault
	}
	if freezeHours, err := strconv.Atoi(settings[domain.SettingKeyAffiliateRebateFreezeHours]); err == nil && freezeHours >= 0 {
		if freezeHours > AffiliateRebateFreezeHoursMax {
			freezeHours = AffiliateRebateFreezeHoursMax
		}
		result.AffiliateRebateFreezeHours = freezeHours
	}
	if durationDays, err := strconv.Atoi(settings[domain.SettingKeyAffiliateRebateDurationDays]); err == nil && durationDays >= 0 {
		if durationDays > AffiliateRebateDurationDaysMax {
			durationDays = AffiliateRebateDurationDaysMax
		}
		result.AffiliateRebateDurationDays = durationDays
	}
	if perInviteeCap, err := strconv.ParseFloat(settings[domain.SettingKeyAffiliateRebatePerInviteeCap], 64); err == nil && perInviteeCap >= 0 {
		result.AffiliateRebatePerInviteeCap = perInviteeCap
	}
	result.AdminRechargeRebateEnabled = settings[domain.SettingKeyAffiliateAdminRechargeEnabled] == "true"
	result.DefaultSubscriptions = ParseDefaultSubscriptions(settings[domain.SettingKeyDefaultSubscriptions])

	// 敏感信息直接返回，方便测试连接时使用
	result.SMTPPassword = settings[domain.SettingKeySMTPPassword]
	result.TurnstileSecretKey = settings[domain.SettingKeyTurnstileSecretKey]
	result.RecaptchaSecretKey = settings[domain.SettingKeyRecaptchaSecretKey]
	result.CapSecretKey = settings[domain.SettingKeyCapSecretKey]
	result.TencentCaptchaAppSecretKey = settings[domain.SettingKeyTencentCaptchaAppSecretKey]
	result.TencentCaptchaCloudSecretID = settings[domain.SettingKeyTencentCaptchaCloudSecretID]
	result.TencentCaptchaCloudSecretKey = settings[domain.SettingKeyTencentCaptchaCloudSecretKey]
	result.AliyunCaptchaAccessKeyID = settings[domain.SettingKeyAliyunCaptchaAccessKeyID]
	result.AliyunCaptchaAccessKeySecret = settings[domain.SettingKeyAliyunCaptchaAccessKeySecret]

	return result
}
