package service

import (
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestGPT6AstraModelIdentityAndCapabilities(t *testing.T) {
	require.Equal(t, "gpt-6-astra", domain.NormalizeKnownOpenAICodexModel("gpt-6-astra"))
	require.Equal(t, "gpt-6-astra", domain.NormalizeKnownOpenAICodexModel("openai/gpt6_astra"))
	require.True(t, domain.IsOpenAIOAuthServableModel("gpt-6-astra"))
	require.True(t, gatewaycore.CodexManifestKnownImageInputModel("gpt-6-astra"))
	require.True(t, gatewaycore.CodexManifestKnownPriorityTierModel("gpt-6-astra"))
	require.True(t, gatewaycore.ShouldAutoInjectPromptCacheKeyForCompat("gpt-6-astra"))
	require.Equal(t, "max", gatewayprotocol.NormalizeOpenAIReasoningEffortForModel("max", "gpt-6-astra"))
	require.Equal(t, "low", gatewayprotocol.NormalizeOpenAIReasoningEffortForModel("minimal", "gpt-6-astra"))
	require.Equal(t, "low", gatewayprotocol.NormalizeOpenAIReasoningEffortForModel("none", "gpt-6-astra"))
	require.Empty(t, domain.NormalizeKnownOpenAICodexModel("gpt-6-orion"))
	require.False(t, gatewaycore.CodexManifestKnownImageInputModel("gpt-6-orion"))
	require.False(t, gatewaycore.ShouldAutoInjectPromptCacheKeyForCompat("gpt-6-orion"))
	require.False(t, domain.IsOpenAIGPT6AstraModel("gpt-5.6-sol"))
}

func TestGPT6AstraOfficialFallbackPricing(t *testing.T) {
	svc := appbilling.NewBillingService(&config.Config{}, nil)
	pricing, err := svc.GetModelPricing("gpt-6-astra")
	require.NoError(t, err)
	requireGPT6AstraPricing(t, pricing)

	tokens := UsageTokens{
		InputTokens:         1000,
		OutputTokens:        100,
		CacheCreationTokens: 200,
		CacheReadTokens:     300,
	}
	standard, err := svc.CalculateCostWithServiceTier("gpt-6-astra", tokens, 1, "")
	require.NoError(t, err)
	expectedStandard := 1000*10e-6 + 100*50e-6 + 200*12.5e-6 + 300*1e-6
	require.InDelta(t, expectedStandard, standard.TotalCost, 1e-12)

	fast, err := svc.CalculateCostWithServiceTier("gpt-6-astra", tokens, 1, "priority")
	require.NoError(t, err)
	require.InDelta(t, expectedStandard*2, fast.TotalCost, 1e-12)
	fastAlias, err := svc.CalculateCostWithServiceTier("gpt-6-astra", tokens, 1, " fast ")
	require.NoError(t, err)
	require.InDelta(t, fast.TotalCost, fastAlias.TotalCost, 1e-12)

	flex, err := svc.CalculateCostWithServiceTier("gpt-6-astra", tokens, 1, "flex")
	require.NoError(t, err)
	require.InDelta(t, expectedStandard*0.5, flex.TotalCost, 1e-12)
}

func TestGPT6AstraLongContextPricing(t *testing.T) {
	svc := appbilling.NewBillingService(&config.Config{}, nil)
	tokens := UsageTokens{InputTokens: 272001, OutputTokens: 100}
	cost, err := svc.CalculateCostWithServiceTier("gpt-6-astra", tokens, 1, "")
	require.NoError(t, err)
	require.True(t, cost.LongContextBillingApplied)
	require.InDelta(t, float64(tokens.InputTokens)*20e-6, cost.InputCost, 1e-10)
	require.InDelta(t, float64(tokens.OutputTokens)*75e-6, cost.OutputCost, 1e-10)
}

func requireGPT6AstraPricing(t *testing.T, pricing *ModelPricing) {
	t.Helper()
	require.NotNil(t, pricing)
	require.InDelta(t, 10e-6, pricing.InputPricePerToken, 1e-12)
	require.InDelta(t, 20e-6, pricing.InputPricePerTokenPriority, 1e-12)
	require.InDelta(t, 50e-6, pricing.OutputPricePerToken, 1e-12)
	require.InDelta(t, 100e-6, pricing.OutputPricePerTokenPriority, 1e-12)
	require.InDelta(t, 12.5e-6, pricing.CacheCreationPricePerToken, 1e-12)
	require.InDelta(t, 25e-6, pricing.CacheCreationPricePerTokenPriority, 1e-12)
	require.InDelta(t, 1e-6, pricing.CacheReadPricePerToken, 1e-12)
	require.InDelta(t, 2e-6, pricing.CacheReadPricePerTokenPriority, 1e-12)
	require.Equal(t, 272000, pricing.LongContextInputThreshold)
	require.InDelta(t, 2.0, pricing.LongContextInputMultiplier, 1e-12)
	require.InDelta(t, 1.5, pricing.LongContextOutputMultiplier, 1e-12)
}
