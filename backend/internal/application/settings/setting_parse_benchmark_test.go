package settings

import (
	"testing"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

var benchmarkParsedSystemSettings *SystemSettings

func BenchmarkSettingServiceParseSettings(b *testing.B) {
	service := NewSettingService(nil, &config.Config{})
	tests := []struct {
		name     string
		settings map[string]string
	}{
		{name: "defaults", settings: map[string]string{}},
		{name: "persisted", settings: map[string]string{
			domain.SettingKeyRegistrationEnabled:               "true",
			domain.SettingKeyEmailVerifyEnabled:                "true",
			domain.SettingKeyClientIPResolutionMode:            "trusted_proxy",
			domain.SettingKeyClientIPTrustedProxies:            `["10.0.0.0/8","2001:db8::/32"]`,
			domain.SettingKeyDefaultConcurrency:                "8",
			domain.SettingKeyDefaultBalance:                    "12.5",
			domain.SettingKeyOIDCConnectEnabled:                "true",
			domain.SettingKeyOIDCConnectIssuerURL:              "https://issuer.example.com",
			domain.SettingKeyOIDCConnectScopes:                 "openid email profile",
			domain.SettingKeyOpenAIAdvancedSchedulerWeightLoad: "2.5",
			domain.SettingKeyAccountQuotaNotifyEmails:          `[{"email":"ops@example.com"}]`,
			SettingKeyDefaultPlatformQuotas:                    `{"openai":{"daily":10}}`,
		}},
	}

	for _, test := range tests {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchmarkParsedSystemSettings = service.ParseSettings(test.settings)
			}
		})
	}
}
