package domain

import (
	"errors"
	"time"
)

const (
	NotificationEmailEventAuthVerifyCode              = "auth.verify_code"
	NotificationEmailEventAuthPasswordReset           = "auth.password_reset"
	NotificationEmailEventNotificationEmailVerifyCode = "notification_email.verify_code"
	NotificationEmailEventSubscriptionPurchaseSuccess = "subscription.purchase_success"
	NotificationEmailEventSubscriptionExpiryReminder  = "subscription.expiry_reminder"
	NotificationEmailEventBalanceLow                  = "balance.low"
	NotificationEmailEventBalanceRechargeSuccess      = "balance.recharge_success"
	NotificationEmailEventAccountQuotaAlert           = "account.quota_alert"
	NotificationEmailEventContentModerationViolation  = "content_moderation.violation_notice"
	NotificationEmailEventContentModerationDisabled   = "content_moderation.account_disabled"
	NotificationEmailEventCyberPolicyNotice           = "content_moderation.cyber_policy_notice"
	NotificationEmailEventOpsAlert                    = "ops.alert"
	NotificationEmailEventOpsScheduledReport          = "ops.scheduled_report"

	NotificationEmailTemplateKeyPrefix    = "notification_email_template:"
	NotificationEmailPreferenceKeyPrefix  = "notification_email_preference:"
	NotificationEmailDeliveryKeyPrefix    = "notification_email_delivery:"
	NotificationEmailLocaleUserKeyPrefix  = "notification_email_locale:user:"
	NotificationEmailLocaleEmailKeyPrefix = "notification_email_locale:email:"
	NotificationEmailUnsubscribeSecretKey = "notification_email_unsubscribe_secret"
	NotificationEmailDefaultLocale        = "en"
	NotificationEmailLocaleChinese        = "zh"
	NotificationEmailMaxSubjectLength     = 200
	NotificationEmailMaxHTMLLength        = 30000
	NotificationEmailUnsubscribeTTL       = 365 * 24 * time.Hour
)

type NotificationEmailSendInput struct {
	Event            string
	Locale           string
	RecipientEmail   string
	RecipientName    string
	UserID           int64
	SourceType       string
	SourceID         string
	ReminderKey      string
	Variables        map[string]string
	RawHTMLVariables map[string]string
}

type NotificationEmailTemplateError struct {
	Err error
}

func (e NotificationEmailTemplateError) Error() string {
	return e.Err.Error()
}

func (e NotificationEmailTemplateError) Unwrap() error {
	return e.Err
}

type NotificationEmailConfigError struct {
	Err error
}

func (e NotificationEmailConfigError) Error() string {
	return e.Err.Error()
}

func (e NotificationEmailConfigError) Unwrap() error {
	return e.Err
}

func ShouldFallbackNotificationEmail(err error) bool {
	if err == nil {
		return false
	}
	var templateErr NotificationEmailTemplateError
	if errors.As(err, &templateErr) {
		return true
	}
	var configErr NotificationEmailConfigError
	return errors.As(err, &configErr)
}
