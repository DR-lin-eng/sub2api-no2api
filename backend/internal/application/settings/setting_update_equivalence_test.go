//go:build unit

package settings

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"sort"
	"testing"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"

	clientip "github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/stretchr/testify/require"
)

var benchmarkSystemSettingUpdates map[string]string

func newSystemSettingsUpdateFixture(svc *SettingService) *SystemSettings {
	settings := svc.ParseSettings(nil)
	settings.RegistrationEmailSuffixWhitelist = []string{" @Example.COM ", "*.EDU.CN"}
	settings.LoginAgreementDocuments = []LoginAgreementDocument{{
		ID:        "terms",
		Title:     " Terms ",
		ContentMD: "Fixture terms",
	}}
	settings.SMTPPassword = " smtp-secret "
	settings.TurnstileSecretKey = "turnstile-secret"
	settings.RecaptchaSecretKey = "recaptcha-secret"
	settings.CapSecretKey = "cap-secret"
	settings.AliyunCaptchaEnabled = true
	settings.AliyunCaptchaAccessKeyID = " aliyun-id "
	settings.AliyunCaptchaAccessKeySecret = " aliyun-secret "
	settings.AliyunCaptchaSceneID = " scene-1 "
	settings.AliyunCaptchaPrefix = " prefix-1 "
	settings.AliyunCaptchaRegion = AliyunCaptchaRegionSGP
	settings.LinuxDoConnectClientSecret = "linuxdo-secret"
	settings.DingTalkConnectClientSecret = "dingtalk-secret"
	settings.OIDCConnectClientSecret = "oidc-secret"
	settings.GitHubOAuthClientSecret = " github-secret "
	settings.GoogleOAuthClientSecret = " google-secret "
	settings.WeChatConnectAppID = " legacy-app "
	settings.WeChatConnectAppSecret = " legacy-secret "
	settings.WeChatConnectOpenAppID = " open-app "
	settings.WeChatConnectOpenAppSecret = " open-secret "
	settings.WeChatConnectMPAppID = " mp-app "
	settings.WeChatConnectMPAppSecret = " mp-secret "
	settings.WeChatConnectMobileAppID = " mobile-app "
	settings.WeChatConnectMobileAppSecret = " mobile-secret "
	settings.ClientIPResolutionMode = clientip.ResolutionModeTrustedProxy
	settings.ClientIPTrustedProxies = []string{"192.0.2.7", "2001:db8::/32"}
	settings.PaymentVisibleMethodAlipaySource = "alipay"
	settings.PaymentVisibleMethodWxpaySource = "easypay"
	settings.TableDefaultPageSize = 50
	settings.TablePageSizeOptions = []int{20, 50, 100}
	settings.OpsMetricsIntervalSeconds = 17
	settings.ChannelMonitorDefaultIntervalSeconds = 31
	settings.CyberSessionBlockTTLSeconds = 47
	settings.OpenAIOAuthSchedulingRateMultiplier = 0.25
	settings.OpenAISessionIDRateLimitEnabled = true
	settings.OpenAISessionIDRateLimitPerMinute = 12
	settings.OpenAIAdvancedSchedulerLBTopK = " 3 "
	settings.OpenAIAdvancedSchedulerWeightPriority = "2.5"
	settings.OpenAIAdvancedSchedulerWeightLoad = "1"
	settings.ClaudeOAuthSystemPromptBlocks = `[{"type":"text","text":"fixture"}]`
	quota := 1.25
	settings.DefaultPlatformQuotas = map[string]*DefaultPlatformQuotaSetting{
		"openai": {DailyLimitUSD: &quota},
	}
	return settings
}

func digestSystemSettingUpdates(t testing.TB, updates map[string]string) string {
	t.Helper()
	keys := make([]string, 0, len(updates))
	for key := range updates {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	entries := make([][2]string, 0, len(keys))
	for _, key := range keys {
		entries = append(entries, [2]string{key, updates[key]})
	}
	payload, err := json.Marshal(entries)
	require.NoError(t, err)
	return fmt.Sprintf("%x", sha256.Sum256(payload))
}

func TestBuildSystemSettingsUpdatesGolden(t *testing.T) {
	svc := NewSettingService(nil, &config.Config{})
	settings := newSystemSettingsUpdateFixture(svc)

	updates, err := svc.BuildSystemSettingsUpdates(context.Background(), settings)
	require.NoError(t, err)
	require.Equal(t, 258, len(updates), "system setting key count")
	require.JSONEq(t, `[]`, updates[domain.SettingKeyFrontendURLAllowlist])
	require.JSONEq(t, `{"enabled":false,"china_origin":"https://sub2apicdnjs.linzefeng.top","global_origin":"https://sub2apiword.chatapi.dpdns.org","unknown_region":"local"}`, updates[domain.SettingKeyFrontendAssets])
	require.NotContains(t, updates, SettingPaymentVisibleMethodAlipayEnabled)
	require.NotContains(t, updates, SettingPaymentVisibleMethodWxpayEnabled)
	require.Equal(t, "false", updates[domain.SettingKeyOpenAIImagesLegacyEnabled])
	require.Equal(t, "false", updates[domain.SettingKeyOpenAILocationEnabled])
	require.Equal(t, "0", updates[domain.SettingKeyOpenAILocationLatitude])
	require.Equal(t, "0", updates[domain.SettingKeyOpenAILocationLongitude])
	require.Equal(t, "false", updates[domain.SettingKeyOpenAIOAuthForceRelayEnabled])
	require.Equal(t, DefaultOpenAIOAuthForceRelayBaseURL, updates[domain.SettingKeyOpenAIOAuthForceRelayBaseURL])
	require.Equal(t, "false", updates[domain.SettingKeyOpenAIOAuthAttestationEnabled])
	require.Equal(t, "false", updates[domain.SettingKeyOpenAILenovoAttributionEnabled])
	require.Equal(t, "false", updates[domain.SettingKeyOpenAIOAuthSchedulingUseAccountRate])
	require.Equal(t, "false", updates[domain.SettingKeyOpenAISchedulingAccountRateFallbackEnabled])
	require.Equal(t, "false", updates[domain.SettingKeyActivityCenterEnabled], "activity center is opt-in")
	require.Equal(t, "false", updates[domain.SettingKeyOpenAIOAuthGatewayRateLimitEnabled])
	require.Equal(t, "60", updates[domain.SettingKeyOpenAIOAuthGatewayRateLimitRPM])
	require.Equal(t, "5", updates[domain.SettingKeyOpenAIOAuthGatewayRateLimitBurst])
	require.Equal(t, "false", updates[domain.SettingKeyOpenAIRequestIntegrityObserveEnabled])
	require.Equal(t, "true", updates[domain.SettingKeyOpenAIRequestTimezoneEnabled])
	require.Equal(t, "Asia/Singapore", updates[domain.SettingKeyOpenAIRequestTimezone])
	require.Equal(t, "20", updates[domain.SettingKeyChannelMonitorTimelinePoints])
	require.Equal(t, "false", updates[domain.SettingKeyChannelMonitorUserGroupScope])
	require.Equal(t, "1", updates[domain.SettingKeyChannelMonitorPassiveMinSamples])
	require.Equal(t, "false", updates[domain.SettingKeyChannelMonitorUserRankingEnabled])
	// Restore retired defaults only in the historical digest comparison, so all
	// remaining settings must still match their previously shipped values.
	baselineUpdates := maps.Clone(updates)
	baselineUpdates[SettingPaymentVisibleMethodAlipayEnabled] = "false"
	baselineUpdates[SettingPaymentVisibleMethodWxpayEnabled] = "false"
	for _, key := range []string{
		domain.SettingKeyFrontendAssets,
		domain.SettingKeyImageIndependentSchedulingEnabled,
		domain.SettingKeyOpenAILocationEnabled,
		domain.SettingKeyOpenAILocationLatitude,
		domain.SettingKeyOpenAILocationLongitude,
		domain.SettingKeyOpenAIImagesLegacyEnabled,
		domain.SettingKeyChannelMonitorTimelinePoints,
		domain.SettingKeyChannelMonitorUserGroupScope,
		domain.SettingKeyChannelMonitorPassiveMinSamples,
		domain.SettingKeyChannelMonitorUserRankingEnabled,
		domain.SettingKeyOpenAIRequestTimezoneEnabled,
		domain.SettingKeyOpenAIRequestTimezone,
		domain.SettingKeyActivityCenterEnabled,
		domain.SettingKeySubscriptionsEnabled,
		domain.SettingKeyOpenAIOAuthGatewayRateLimitEnabled,
		domain.SettingKeyOpenAIOAuthGatewayRateLimitRPM,
		domain.SettingKeyOpenAIOAuthGatewayRateLimitBurst,
		domain.SettingKeyOpenAIRequestIntegrityObserveEnabled,
		domain.SettingKeyOpenAIOAuthForceRelayEnabled,
		domain.SettingKeyOpenAIOAuthForceRelayBaseURL,
		domain.SettingKeyOpenAIOAuthAttestationEnabled,
		domain.SettingKeyOpenAILenovoAttributionEnabled,
		domain.SettingKeyOpenAIOAuthSchedulingUseAccountRate,
		domain.SettingKeyOpenAISchedulingAccountRateFallbackEnabled,
		domain.SettingKeyCyberPolicyUserAllowlist,
		domain.SettingKeyFrontendURLAllowlist,
		SettingKeyCNModelCNYPricingEnabled,
	} {
		delete(baselineUpdates, key)
	} // All previously shipped settings keep their exact baseline digest.
	require.Equal(t, "19efb9565a3e6cc565bd2c8ae64220025a522b6a975626bc57f30db9530d3420", digestSystemSettingUpdates(t, baselineUpdates), "system setting digest")
	require.Equal(t, []string{"@example.com", "*.edu.cn"}, settings.RegistrationEmailSuffixWhitelist)
	require.Equal(t, clientip.ResolutionModeTrustedProxy, settings.ClientIPResolutionMode)
	require.Equal(t, []string{"192.0.2.7/32", "2001:db8::/32"}, settings.ClientIPTrustedProxies)
	require.Equal(t, "open-app", settings.WeChatConnectOpenAppID)
	require.Equal(t, "open-secret", settings.WeChatConnectOpenAppSecret)
	require.Equal(t, TencentCaptchaRegionCN, settings.TencentCaptchaRegion)
	require.Equal(t, "3", settings.OpenAIAdvancedSchedulerLBTopK)
}

func TestBuildSystemSettingsUpdatesPreservesSecretOverwriteSemantics(t *testing.T) {
	svc := NewSettingService(nil, &config.Config{})
	secretKeys := []string{
		domain.SettingKeySMTPPassword,
		domain.SettingKeyTurnstileSecretKey,
		domain.SettingKeyRecaptchaSecretKey,
		domain.SettingKeyCapSecretKey,
		domain.SettingKeyAliyunCaptchaAccessKeySecret,
		domain.SettingKeyLinuxDoConnectClientSecret,
		domain.SettingKeyDingTalkConnectClientSecret,
		domain.SettingKeyOIDCConnectClientSecret,
		domain.SettingKeyGitHubOAuthClientSecret,
		domain.SettingKeyGoogleOAuthClientSecret,
		domain.SettingKeyWeChatConnectAppSecret,
		domain.SettingKeyWeChatConnectOpenAppSecret,
		domain.SettingKeyWeChatConnectMPAppSecret,
		domain.SettingKeyWeChatConnectMobileAppSecret,
	}

	emptyUpdates, err := svc.BuildSystemSettingsUpdates(context.Background(), &SystemSettings{})
	require.NoError(t, err)
	for _, key := range secretKeys {
		require.NotContains(t, emptyUpdates, key)
	}

	settings := newSystemSettingsUpdateFixture(svc)
	updates, err := svc.BuildSystemSettingsUpdates(context.Background(), settings)
	require.NoError(t, err)
	want := map[string]string{
		domain.SettingKeySMTPPassword:                 " smtp-secret ",
		domain.SettingKeyTurnstileSecretKey:           "turnstile-secret",
		domain.SettingKeyRecaptchaSecretKey:           "recaptcha-secret",
		domain.SettingKeyCapSecretKey:                 "cap-secret",
		domain.SettingKeyAliyunCaptchaAccessKeySecret: "aliyun-secret",
		domain.SettingKeyLinuxDoConnectClientSecret:   "linuxdo-secret",
		domain.SettingKeyDingTalkConnectClientSecret:  "dingtalk-secret",
		domain.SettingKeyOIDCConnectClientSecret:      "oidc-secret",
		domain.SettingKeyGitHubOAuthClientSecret:      "github-secret",
		domain.SettingKeyGoogleOAuthClientSecret:      "google-secret",
		domain.SettingKeyWeChatConnectAppSecret:       "legacy-secret",
		domain.SettingKeyWeChatConnectOpenAppSecret:   "open-secret",
		domain.SettingKeyWeChatConnectMPAppSecret:     "mp-secret",
		domain.SettingKeyWeChatConnectMobileAppSecret: "mobile-secret",
	}
	for key, value := range want {
		require.Equal(t, value, updates[key], key)
	}
}

func TestBuildSystemSettingsUpdatesPreservesFirstErrorOrder(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*SystemSettings)
		reason string
	}{
		{
			name: "scheduler before registration whitelist",
			mutate: func(settings *SystemSettings) {
				settings.SchedulerV2CandidateLimit = 10
				settings.SchedulerV2ScanLimit = 1
				settings.RegistrationEmailSuffixWhitelist = []string{"@invalid_domain"}
			},
			reason: "INVALID_SCHEDULER_V2_LIMITS",
		},
		{
			name: "default subscription before registration whitelist",
			mutate: func(settings *SystemSettings) {
				settings.DefaultSubscriptions = []DefaultSubscriptionSetting{
					{GroupID: 7, ValidityDays: 30},
					{GroupID: 7, ValidityDays: 60},
				}
				settings.RegistrationEmailSuffixWhitelist = []string{"@invalid_domain"}
			},
			reason: "DEFAULT_SUBSCRIPTION_GROUP_DUPLICATE",
		},
		{
			name: "registration whitelist before payment source",
			mutate: func(settings *SystemSettings) {
				settings.RegistrationEmailSuffixWhitelist = []string{"@invalid_domain"}
				settings.PaymentVisibleMethodAlipaySource = "invalid"
			},
			reason: "INVALID_REGISTRATION_EMAIL_SUFFIX_WHITELIST",
		},
		{
			name: "payment source before scheduler overrides",
			mutate: func(settings *SystemSettings) {
				settings.PaymentVisibleMethodAlipaySource = "invalid"
				settings.OpenAIOAuthSchedulingRateMultiplier = -1
			},
			reason: "INVALID_PAYMENT_VISIBLE_METHOD_SOURCE",
		},
		{
			name: "scheduler overrides before client ip mode",
			mutate: func(settings *SystemSettings) {
				settings.OpenAIOAuthSchedulingRateMultiplier = -1
				settings.ClientIPResolutionMode = "invalid"
			},
			reason: "INVALID_OPENAI_OAUTH_SCHEDULING_RATE_MULTIPLIER",
		},
		{
			name: "client ip mode before trusted proxies",
			mutate: func(settings *SystemSettings) {
				settings.ClientIPResolutionMode = "invalid"
				settings.ClientIPTrustedProxies = []string{"invalid"}
			},
			reason: "INVALID_CLIENT_IP_RESOLUTION_MODE",
		},
		{
			name: "trusted proxies before prompt blocks",
			mutate: func(settings *SystemSettings) {
				settings.ClientIPResolutionMode = clientip.ResolutionModeAutoCompat
				settings.ClientIPTrustedProxies = []string{"invalid"}
				settings.ClaudeOAuthSystemPromptBlocks = "{"
			},
			reason: "INVALID_CLIENT_IP_TRUSTED_PROXIES",
		},
		{
			name: "prompt blocks before platform quotas",
			mutate: func(settings *SystemSettings) {
				settings.ClaudeOAuthSystemPromptBlocks = "{"
				settings.DefaultPlatformQuotas = map[string]*DefaultPlatformQuotaSetting{"invalid": nil}
			},
			reason: "INVALID_CLAUDE_OAUTH_SYSTEM_PROMPT_BLOCKS",
		},
		{
			name: "platform quotas last",
			mutate: func(settings *SystemSettings) {
				settings.DefaultPlatformQuotas = map[string]*DefaultPlatformQuotaSetting{"invalid": nil}
			},
			reason: "INVALID_DEFAULT_PLATFORM_QUOTA",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewSettingService(nil, &config.Config{})
			settings := &SystemSettings{}
			tt.mutate(settings)
			_, err := svc.BuildSystemSettingsUpdates(context.Background(), settings)
			require.Error(t, err)
			require.Equal(t, tt.reason, infraerrors.Reason(err))
		})
	}
}

func BenchmarkBuildSystemSettingsUpdates(b *testing.B) {
	svc := NewSettingService(nil, &config.Config{})
	base := newSystemSettingsUpdateFixture(svc)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		settings := *base
		updates, err := svc.BuildSystemSettingsUpdates(context.Background(), &settings)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkSystemSettingUpdates = updates
	}
}
