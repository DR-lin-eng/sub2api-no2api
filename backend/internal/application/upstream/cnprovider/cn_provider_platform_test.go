package cnprovider

import (
	"context"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCNProviderPlatformsUseIndependentOpenAICompatiblePools(t *testing.T) {
	tests := []struct {
		platform string
		baseURL  string
		model    string
	}{
		{domain.PlatformKimi, domain.DefaultKimiPayGBaseURL, "kimi-k3"},
		{domain.PlatformZhipu, domain.DefaultZhipuPayGBaseURL, "glm-5.3"},
		{domain.PlatformDeepseek, domain.DefaultDeepseekBaseURL, "deepseek-flash"},
		{domain.PlatformMiniMax, domain.DefaultMiniMaxBaseURL, "MiniMax-M3"},
	}
	for _, tt := range tests {
		t.Run(tt.platform, func(t *testing.T) {
			account := &domain.Account{
				ID: 42, Platform: tt.platform, Type: domain.AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "provider-key"},
			}
			require.True(t, domain.IsCNProvider(tt.platform))
			require.True(t, account.IsCNProvider())
			require.True(t, account.IsOpenAICompatible())
			require.Equal(t, tt.baseURL, account.GetOpenAIBaseURL())
			require.Equal(t, "provider-key", account.GetOpenAIProtocolAPIKey())
			require.Equal(t, tt.platform, appscheduler.NormalizeOpenAICompatiblePlatform(tt.platform))
			require.True(t, domain.ShouldForwardOpenAIResponsesViaRawChatCompletions(account))
			platform, ok := approuting.DetectModelPlatform(tt.model)
			require.True(t, ok)
			require.Equal(t, tt.platform, platform)
			require.Equal(t, "", (&domain.Group{Platform: tt.platform}).ResolveMessagesDispatchModel("claude-sonnet-4-6"))
			require.Equal(t, tt.platform, gatewaycore.QuotaPlatform(context.Background(), &domain.APIKey{Group: &domain.Group{Platform: tt.platform}}))
		})
	}
}

func TestCNProviderBaseURLOverridesAndCodingDefaults(t *testing.T) {
	custom := &domain.Account{
		Platform: domain.PlatformDeepseek, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "key", "base_url": " https://relay.example/v1 "},
	}
	require.Equal(t, "https://relay.example/v1", custom.GetOpenAIBaseURL())

	kimiCoding := &domain.Account{
		Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "key", "account_mode": domain.AccountModeCoding},
	}
	require.Equal(t, domain.DefaultKimiCodingBaseURL, kimiCoding.GetOpenAIBaseURL())
	require.True(t, kimiCoding.IsCodingPlan())
}

func BenchmarkNormalizeCNProviderPlatform(b *testing.B) {
	platforms := []string{domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = appscheduler.NormalizeOpenAICompatiblePlatform(platforms[i&3])
	}
}
