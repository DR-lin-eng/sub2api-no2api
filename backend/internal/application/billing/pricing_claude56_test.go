package billing

import (
	"os"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/stretchr/testify/require"
)

func TestClaude56PriceSourcesAndFast(t *testing.T) {
	raw, err := os.ReadFile("../../../resources/model-pricing/model_prices_and_context_window.json")
	require.NoError(t, err)
	catalog := &PricingService{}
	catalog.pricingData, err = catalog.ParsePricingData(raw)
	require.NoError(t, err)
	stale := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"claude-opus-5": {InputCostPerToken: 90e-6}, "claude-opus-5-5": {InputCostPerToken: 99e-6}, "claude-sonnet-5-5": {InputCostPerToken: 99e-6},
	}}
	for name, source := range map[string]*PricingService{"bundled": catalog, "stale": stale, "offline": nil} {
		t.Run(name, func(t *testing.T) {
			svc := NewBillingService(&config.Config{}, source)
			require.NotSame(t, svc.fallbackPrices["claude-opus-5-5"], svc.fallbackPrices[claude.Opus56])
			require.NotSame(t, svc.fallbackPrices["claude-sonnet-5-5"], svc.fallbackPrices[claude.Sonnet56])
			for _, item := range []struct {
				model                            string
				input, output, short, long, read float64
			}{
				{claude.Opus56, 4, 20, 5, 8, .2}, {claude.Sonnet56, 2, 10, 2.5, 4, .1},
			} {
				for _, model := range []string{item.model, "global.anthropic." + item.model, "anthropic/" + item.model[:len(item.model)-2] + ".6", "models/" + item.model + "@20261221", item.model + "-high", "antigravity/" + item.model + "-medium", item.model + "-low"} {
					card, err := svc.GetModelPricing(model)
					require.NoError(t, err)
					require.InDelta(t, item.input, card.InputPricePerToken*1e6, 1e-10, model)
					require.InDelta(t, item.output, card.OutputPricePerToken*1e6, 1e-10, model)
					require.InDelta(t, item.short, card.CacheCreation5mPrice*1e6, 1e-10, model)
					require.InDelta(t, item.long, card.CacheCreation1hPrice*1e6, 1e-10, model)
					require.InDelta(t, item.read, card.CacheReadPricePerToken*1e6, 1e-10, model)
				}
			}
			long, err := svc.CalculateCost(claude.Opus56, domain.UsageTokens{InputTokens: 1000000}, 1)
			require.NoError(t, err)
			require.InDelta(t, 4.0, long.TotalCost, 1e-12)
			tokens := domain.UsageTokens{InputTokens: 100, OutputTokens: 12, CacheReadTokens: 73, CacheCreationTokens: 30, CacheCreation5mTokens: 10, CacheCreation1hTokens: 20}
			standard, err := svc.CalculateCost(claude.Opus56, tokens, 1)
			require.NoError(t, err)
			require.InDelta(t, (400+240+14.6+50+160)*1e-6, standard.TotalCost, 1e-12)
			fast, err := svc.CalculateCostWithServiceTier(claude.Opus56, tokens, 1, "fast")
			require.NoError(t, err)
			require.InDelta(t, standard.TotalCost*2, fast.TotalCost, 1e-12)
			require.InDelta(t, standard.CacheCreationCost*2, fast.CacheCreationCost, 1e-12)
			multiplier := 1.3
			channel, err := svc.CalculateCostInternalWithPolicy(claude.Opus56, tokens, 1, nil, "fast", &domain.ChannelModelPricing{FastMultiplier: &multiplier}, true)
			require.NoError(t, err)
			require.InDelta(t, standard.TotalCost*multiplier, channel.TotalCost, 1e-12)
		})
	}
}

func TestClaude56CatalogIsolationAndSpecificPrices(t *testing.T) {
	old := &LiteLLMModelPricing{InputCostPerToken: 99e-6}
	custom := &LiteLLMModelPricing{InputCostPerToken: 6e-6}
	tier := &LiteLLMModelPricing{InputCostPerToken: 8e-6}
	catalog := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"claude-opus-5-5": old, "claude-sonnet-5-5": old, claude.Opus56: custom, claude.Sonnet56: custom, claude.Sonnet56 + "-high": tier,
	}}
	require.Same(t, custom, catalog.GetModelPricing("anthropic/claude-opus-5.6"))
	require.Same(t, custom, catalog.GetModelPricing("claude-sonnet-5-6-low"))
	require.Same(t, tier, catalog.GetModelPricing("claude-sonnet-5-6-high"))
	require.Nil(t, catalog.GetModelPricing("claude-opus-5"))
	require.Same(t, old, catalog.GetModelPricing("claude-opus-5-5-high"))
	delete(catalog.pricingData, claude.Opus56)
	delete(catalog.pricingData, claude.Sonnet56)
	require.Equal(t, 4e-6, catalog.GetModelPricing(claude.Opus56).InputCostPerToken)
	require.Equal(t, .1e-6, catalog.GetModelPricing(claude.Sonnet56).CacheReadInputTokenCost)
	require.Nil(t, catalog.GetIdentifiedModelPricing("claude-opus-5-60"))
}
