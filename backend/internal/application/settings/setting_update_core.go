package settings

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func writeRegistrationSystemSettingUpdates(updates map[string]string, settings *SystemSettings) error {
	updates[domain.SettingKeyRegistrationEnabled] = strconv.FormatBool(settings.RegistrationEnabled)
	updates[domain.SettingKeyEmailVerifyEnabled] = strconv.FormatBool(settings.EmailVerifyEnabled)
	registrationEmailSuffixWhitelistJSON, err := json.Marshal(settings.RegistrationEmailSuffixWhitelist)
	if err != nil {
		return fmt.Errorf("marshal registration email suffix whitelist: %w", err)
	}
	updates[domain.SettingKeyRegistrationEmailSuffixWhitelist] = string(registrationEmailSuffixWhitelistJSON)
	updates[domain.SettingKeyPromoCodeEnabled] = strconv.FormatBool(settings.PromoCodeEnabled)
	updates[domain.SettingKeyPasswordResetEnabled] = strconv.FormatBool(settings.PasswordResetEnabled)
	updates[domain.SettingKeyFrontendURL] = settings.FrontendURL
	if settings.FrontendURLAllowlist != nil {
		normalized, err := config.NormalizeFrontendURLAllowlist(settings.FrontendURLAllowlist)
		if err != nil {
			return fmt.Errorf("frontend_url_allowlist: %w", err)
		}
		settings.FrontendURLAllowlist = normalized
		frontendURLAllowlistJSON, err := json.Marshal(normalized)
		if err != nil {
			return fmt.Errorf("marshal frontend URL allowlist: %w", err)
		}
		updates[domain.SettingKeyFrontendURLAllowlist] = string(frontendURLAllowlistJSON)
	}
	updates[domain.SettingKeyInvitationCodeEnabled] = strconv.FormatBool(settings.InvitationCodeEnabled)
	updates[domain.SettingKeyTotpEnabled] = strconv.FormatBool(settings.TotpEnabled)
	updates[domain.SettingKeyPasskeyEnabled] = strconv.FormatBool(settings.PasskeyEnabled)
	updates[domain.SettingKeySessionBindingEnabled] = strconv.FormatBool(settings.SessionBindingEnabled)
	updates[domain.SettingKeyStepUpEnabled] = strconv.FormatBool(settings.StepUpEnabled)
	updates[domain.SettingKeyAuditLogRetentionDays] = strconv.Itoa(settings.AuditLogRetentionDays)
	settings.LoginAgreementMode = normalizeLoginAgreementMode(settings.LoginAgreementMode)
	settings.LoginAgreementUpdatedAt = strings.TrimSpace(settings.LoginAgreementUpdatedAt)
	if settings.LoginAgreementUpdatedAt == "" {
		settings.LoginAgreementUpdatedAt = defaultLoginAgreementDate
	}
	loginAgreementDocumentsJSON, err := marshalLoginAgreementDocuments(settings.LoginAgreementDocuments)
	if err != nil {
		return err
	}
	updates[domain.SettingKeyLoginAgreementEnabled] = strconv.FormatBool(settings.LoginAgreementEnabled)
	updates[domain.SettingKeyLoginAgreementMode] = settings.LoginAgreementMode
	updates[domain.SettingKeyLoginAgreementUpdatedAt] = settings.LoginAgreementUpdatedAt
	updates[domain.SettingKeyLoginAgreementDocuments] = loginAgreementDocumentsJSON
	return nil
}

func writeAccessSystemSettingUpdates(updates map[string]string, settings *SystemSettings, clientIPTrustedProxiesJSON string) {
	// Only overwrite stored secrets when the request carries a replacement.
	updates[domain.SettingKeySMTPHost] = settings.SMTPHost
	updates[domain.SettingKeySMTPPort] = strconv.Itoa(settings.SMTPPort)
	updates[domain.SettingKeySMTPUsername] = settings.SMTPUsername
	if settings.SMTPPassword != "" {
		updates[domain.SettingKeySMTPPassword] = settings.SMTPPassword
	}
	updates[domain.SettingKeySMTPFrom] = settings.SMTPFrom
	updates[domain.SettingKeySMTPFromName] = settings.SMTPFromName
	updates[domain.SettingKeySMTPUseTLS] = strconv.FormatBool(settings.SMTPUseTLS)

	updates[domain.SettingKeyTurnstileEnabled] = strconv.FormatBool(settings.TurnstileEnabled)
	updates[domain.SettingKeyTurnstileSiteKey] = settings.TurnstileSiteKey
	if settings.TurnstileSecretKey != "" {
		updates[domain.SettingKeyTurnstileSecretKey] = settings.TurnstileSecretKey
	}
	updates[domain.SettingKeyRecaptchaEnabled] = strconv.FormatBool(settings.RecaptchaEnabled)
	updates[domain.SettingKeyRecaptchaSiteKey] = settings.RecaptchaSiteKey
	if settings.RecaptchaSecretKey != "" {
		updates[domain.SettingKeyRecaptchaSecretKey] = settings.RecaptchaSecretKey
	}
	updates[domain.SettingKeyCapEnabled] = strconv.FormatBool(settings.CapEnabled)
	updates[domain.SettingKeyCapAPIEndpoint] = strings.TrimRight(strings.TrimSpace(settings.CapAPIEndpoint), "/")
	if settings.CapSecretKey != "" {
		updates[domain.SettingKeyCapSecretKey] = settings.CapSecretKey
	}
	updates[domain.SettingKeyTencentCaptchaEnabled] = strconv.FormatBool(settings.TencentCaptchaEnabled)
	updates[domain.SettingKeyTencentCaptchaAppID] = strings.TrimSpace(settings.TencentCaptchaAppID)
	if settings.TencentCaptchaAppSecretKey != "" {
		updates[domain.SettingKeyTencentCaptchaAppSecretKey] = settings.TencentCaptchaAppSecretKey
	}
	if settings.TencentCaptchaCloudSecretID != "" {
		updates[domain.SettingKeyTencentCaptchaCloudSecretID] = settings.TencentCaptchaCloudSecretID
	}
	if settings.TencentCaptchaCloudSecretKey != "" {
		updates[domain.SettingKeyTencentCaptchaCloudSecretKey] = settings.TencentCaptchaCloudSecretKey
	}
	updates[domain.SettingKeyTencentCaptchaRegion] = NormalizeTencentCaptchaRegion(settings.TencentCaptchaRegion)
	updates[domain.SettingKeyAliyunCaptchaEnabled] = strconv.FormatBool(settings.AliyunCaptchaEnabled)
	if settings.AliyunCaptchaAccessKeyID != "" {
		updates[domain.SettingKeyAliyunCaptchaAccessKeyID] = strings.TrimSpace(settings.AliyunCaptchaAccessKeyID)
	}
	if settings.AliyunCaptchaAccessKeySecret != "" {
		updates[domain.SettingKeyAliyunCaptchaAccessKeySecret] = strings.TrimSpace(settings.AliyunCaptchaAccessKeySecret)
	}
	updates[domain.SettingKeyAliyunCaptchaSceneID] = strings.TrimSpace(settings.AliyunCaptchaSceneID)
	updates[domain.SettingKeyAliyunCaptchaPrefix] = strings.TrimSpace(settings.AliyunCaptchaPrefix)
	updates[domain.SettingKeyAliyunCaptchaRegion] = NormalizeAliyunCaptchaRegion(settings.AliyunCaptchaRegion)
	updates[domain.SettingKeyLocalCaptchaEnabled] = strconv.FormatBool(settings.LocalCaptchaEnabled)
	updates[domain.SettingKeyAPIKeyACLTrustForwardedIP] = strconv.FormatBool(settings.APIKeyACLTrustForwardedIP)
	updates[domain.SettingKeyClientIPResolutionMode] = settings.ClientIPResolutionMode
	updates[domain.SettingKeyClientIPTrustedProxies] = clientIPTrustedProxiesJSON
}
