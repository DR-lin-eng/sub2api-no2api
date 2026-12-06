//go:build unit

package service

import (
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCommandCodeDefaultProtocolRouting(t *testing.T) {
	t.Parallel()
	account := &Account{Platform: PlatformCommandCode, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}
	require.True(t, account.RoutesProtocolByModel())
	require.True(t, account.IsMultiProtocolAPIKey())
	require.False(t, account.IsCNProvider())
	require.Equal(t, APIProtocolAnthropic, account.ResolveOpenCodeGoUpstreamProtocol("claude-sonnet-4-6"))
	require.Equal(t, APIProtocolResponses, account.ResolveOpenCodeGoUpstreamProtocol("gpt-5.5"))
	require.Equal(t, APIProtocolChatCompletions, account.ResolveOpenCodeGoUpstreamProtocol("deepseek/deepseek-v4-flash"))
	require.Equal(t, DefaultCommandCodeBaseURL, account.GetOpenAIBaseURL())
	require.Equal(t, DefaultCommandCodeAnthropicBaseURL, account.GetAnthropicProtocolBaseURL())
}

func TestCommandCodeAccountRulesOverrideDefaults(t *testing.T) {
	t.Parallel()
	account := &Account{Platform: PlatformCommandCode, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"protocol_rules": []any{map[string]any{"pattern": "gpt-*", "protocol": APIProtocolChatCompletions}},
	}}
	require.Equal(t, APIProtocolChatCompletions, account.ResolveOpenCodeGoUpstreamProtocol("gpt-5.5"))
	require.Equal(t, APIProtocolChatCompletions, account.ResolveOpenCodeGoUpstreamProtocol("claude-sonnet-4-6"))
}

func TestClineOnlyRoutesChatCompletions(t *testing.T) {
	t.Parallel()
	account := &Account{Platform: PlatformCline, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"protocol_rules": []any{
			map[string]any{"pattern": "claude-*", "protocol": APIProtocolAnthropic},
			map[string]any{"pattern": "gpt-*", "protocol": APIProtocolResponses},
		},
	}}
	require.True(t, account.RoutesProtocolByModel())
	for _, model := range []string{"claude-sonnet-4-6", "gpt-5.5", "deepseek/deepseek-v4-flash"} {
		require.Equal(t, APIProtocolChatCompletions, account.ResolveOpenCodeGoUpstreamProtocol(model), model)
	}
	require.Equal(t, DefaultClineBaseURL, account.GetOpenAIBaseURL())
	require.False(t, account.SupportsNativeCNResponses())
}

func TestModelRoutedProvidersKeepExistingOwners(t *testing.T) {
	t.Parallel()
	require.True(t, domain.IsModelRoutedProvider(PlatformOpenCodeGo))
	for _, platform := range []string{PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax, PlatformTypeSafe, PlatformOpenAI} {
		require.False(t, domain.IsModelRoutedProvider(platform), platform)
	}
	require.Contains(t, appsettings.AllowedQuotaPlatforms, PlatformCommandCode)
	require.Contains(t, appsettings.AllowedQuotaPlatforms, PlatformCline)
	require.Contains(t, appsettings.AllowedQuotaPlatforms, PlatformMultimodal)
	require.NotContains(t, appsettings.AllowedQuotaPlatforms, PlatformComposite)
}

func BenchmarkResolveModelRoutedUpstreamProtocol(b *testing.B) {
	account := &Account{Platform: PlatformCommandCode, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}
	models := []string{"claude-sonnet-4-6", "gpt-5.5", "deepseek/deepseek-v4-flash"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = account.ResolveOpenCodeGoUpstreamProtocol(models[i%len(models)])
	}
}

func BenchmarkIsMultiProtocolAPIKeyProvider(b *testing.B) {
	platforms := []string{PlatformOpenAI, PlatformKimi, PlatformOpenCodeGo, PlatformCommandCode, PlatformCline, PlatformTypeSafe}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = domain.IsMultiProtocolAPIKeyProvider(platforms[i%len(platforms)])
	}
}
