package gateway

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/stretchr/testify/require"
)

func TestGPT61TerraIdentityAndCapabilities(t *testing.T) {
	for _, model := range []string{"gpt-6.1-terra", "openai/gpt6.1_terra", "gpt-6.1-terra-max", "gpt-6.1-terra-openai-compact"} {
		require.Equal(t, "gpt-6.1-terra", domain.NormalizeKnownOpenAICodexModel(model), model)
		require.True(t, domain.IsOpenAIGPT6Model(model), model)
		require.True(t, CodexManifestKnownImageInputModel(model), model)
		require.True(t, CodexManifestKnownPriorityTierModel(model), model)
	}
	require.Empty(t, domain.NormalizeKnownOpenAICodexModel("gpt-6.1-terra-unknown"))
	require.False(t, domain.IsOpenAIGPT6Model("gpt-6.1-terra-unknown"))
	require.Contains(t, openai.DefaultModelIDs(), "gpt-6.1-terra")
	require.True(t, domain.IsOpenAIOAuthServableModel("gpt-6.1-terra"))
	require.True(t, ShouldAutoInjectPromptCacheKeyForCompat("gpt-6.1-terra"))
	for _, effort := range []string{"none", "low", "medium", "high", "xhigh", "max"} {
		require.Equal(t, effort, gatewayprotocol.NormalizeOpenAIReasoningEffortForModel(effort, "gpt-6.1-terra"))
	}
	require.Equal(t, "none", gatewayprotocol.NormalizeOpenAIReasoningEffortForModel("minimal", "gpt-6.1-terra"))
	d := modelcatalog.KnownFallback("gpt-6.1-terra")
	require.JSONEq(t, `1050000`, string(d["context_window"]))
	require.JSONEq(t, `128000`, string(d["max_output_tokens"]))
	require.JSONEq(t, `["none","low","medium","high","xhigh","max"]`, string(d["supported_reasoning_levels"]))
}

func TestOpenAIUltrafastUnifiedChannelPricing(t *testing.T) {
	svc := appbilling.NewBillingService(&config.Config{}, nil)
	resolver := appbilling.NewModelPricingResolver(nil, svc)
	resolved := &domain.ResolvedPricing{Mode: domain.BillingModeToken, Source: appbilling.PricingSourceChannel,
		BasePricing: &domain.ModelPricing{InputPricePerToken: 3e-6, OutputPricePerToken: 7e-6,
			CacheCreationPricePerToken: 4e-6, CacheReadPricePerToken: 0.3e-6,
			ApplyServiceTierMultiplier: true}}
	input := appbilling.CostInput{Ctx: context.Background(), Model: "gpt-6.1-sol", RateMultiplier: 1,
		Tokens:   domain.UsageTokens{InputTokens: 1000, OutputTokens: 10, CacheCreationTokens: 200, CacheReadTokens: 100},
		Resolver: resolver, Resolved: resolved}
	base, err := svc.CalculateCostUnified(input)
	require.NoError(t, err)
	input.ServiceTier = "ultrafast"
	ultra, err := svc.CalculateCostUnified(input)
	require.NoError(t, err)
	require.InDelta(t, base.TotalCost*6, ultra.TotalCost, 1e-12)
	require.Zero(t, resolved.BasePricing.LongContextInputThreshold, "shared channel pricing must stay immutable")
}
