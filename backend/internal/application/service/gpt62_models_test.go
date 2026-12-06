//go:build unit

package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPT62DiscoveryAndAliases(t *testing.T) {
	for _, family := range []string{"astra", "sol"} {
		model := "gpt-6.2-" + family
		for _, alias := range []string{model, "openai/GPT6.2_" + strings.ToUpper(family), model + "-max", model + "-2026-11-18", model + "-openai-compact"} {
			require.Equal(t, model, domain.NormalizeKnownOpenAICodexModel(alias))
			require.True(t, domain.IsOpenAIOAuthServableModel(alias))
			require.True(t, gatewaycore.ShouldAutoInjectPromptCacheKeyForCompat(alias))
		}
		require.Contains(t, openai.DefaultModelIDs(), model)
		descriptor := modelcatalog.KnownFallback(model)
		require.JSONEq(t, `1050000`, string(descriptor["context_window"]))
		require.JSONEq(t, `128000`, string(descriptor["max_output_tokens"]))
		require.JSONEq(t, `["low","medium","high","xhigh","max"]`, string(descriptor["supported_reasoning_levels"]))
		manifest := gatewaycore.ConvertOpenAIModelListToCodexManifest([]byte(fmt.Sprintf(`{"data":[{"id":%q}]}`, model)))
		require.Equal(t, model, gjson.GetBytes(manifest, "models.0.slug").String())
		require.Equal(t, int64(1050000), gjson.GetBytes(manifest, "models.0.context_window").Int())
		request := &apicompat.AnthropicRequest{Model: model + "-2026-11-18"}
		gatewaycore.ApplyOpenAICompatModelNormalization(request)
		require.Equal(t, model, request.Model)
		require.Nil(t, request.OutputConfig, "a snapshot date must not become a reasoning effort")
	}
	for _, unknown := range []string{"gpt-6.2", "gpt-6.2-orion", "gpt-6.2-astra-unknown", "gpt-6.2-sol-unknown"} {
		require.Empty(t, domain.NormalizeKnownOpenAICodexModel(unknown))
		require.False(t, domain.IsOpenAIOAuthServableModel(unknown))
		require.False(t, domain.IsOpenAIGPT62Model(unknown))
	}
}

func TestGPT62UltrafastPromotionPacificBoundaryAndOverrides(t *testing.T) {
	for _, model := range []string{"gpt-6.2-astra", "openai/gpt6.2_sol-max"} {
		for _, source := range []string{PricingSourceFallback, PricingSourceLiteLLM, PricingSourceChannel} {
			svc := appbilling.NewBillingService(&config.Config{}, nil)
			resolver := appbilling.NewModelPricingResolver(nil, svc)
			// An explicit catalog/channel Standard card must retain its own prices.
			base := &ModelPricing{InputPricePerToken: 3e-6, OutputPricePerToken: 7e-6,
				CacheReadPricePerToken: 0.3e-6, CacheCreationPricePerToken: 4e-6, ApplyServiceTierMultiplier: true}
			original := *base
			resolved := &ResolvedPricing{Mode: BillingModeToken, Source: source, BasePricing: base}
			for _, tc := range []struct {
				at     string
				factor float64
			}{{"2027-03-01T07:59:59.999999999Z", 3}, {"2027-03-01T08:00:00Z", 6}, {"2027-03-01T16:00:00+08:00", 6}} {
				at, err := time.Parse(time.RFC3339Nano, tc.at)
				require.NoError(t, err)
				for _, contextSize := range []int{272000, 272001} {
					input := CostInput{Ctx: context.Background(), Model: model, RateMultiplier: 0.5, Resolver: resolver, Resolved: resolved,
						PricingAt: at, ServiceTier: "ultrafast", Tokens: UsageTokens{InputTokens: contextSize - 300, CacheReadTokens: 100, CacheCreationTokens: 200, OutputTokens: 10}}
					cost, err := svc.CalculateCostUnified(input)
					require.NoError(t, err)
					inputFactor, outputFactor := 1.0, 1.0
					if contextSize > 272000 {
						inputFactor, outputFactor = 2, 1.5
					}
					want := ((float64(input.Tokens.InputTokens)*3e-6+100*0.3e-6+200*4e-6)*inputFactor + 10*7e-6*outputFactor) * tc.factor
					require.InDelta(t, want, cost.TotalCost, 1e-12, "%s %s %s", model, source, tc.at)
					require.InDelta(t, want*0.5, cost.ActualCost, 1e-12)
					require.Equal(t, original, *base, "price snapshots must stay immutable across the promotion boundary")
				}
			}
		}
	}
}

func TestGPT62UltrafastPromotionWithoutResolver(t *testing.T) {
	svc := appbilling.NewBillingService(&config.Config{}, nil)
	for model, inputRate := range map[string]float64{"gpt-6.2-astra": 8e-6, "gpt-6.2-sol": 2e-6} {
		for _, tc := range []struct {
			at     time.Time
			factor float64
		}{{time.Date(2027, 3, 1, 7, 59, 59, 0, time.UTC), 3}, {time.Date(2027, 3, 1, 8, 0, 0, 0, time.UTC), 6}} {
			cost, err := svc.CalculateCostUnified(CostInput{Model: model, PricingAt: tc.at, Tokens: UsageTokens{InputTokens: 100}, RateMultiplier: 1, ServiceTier: "ultrafast"})
			require.NoError(t, err)
			require.InDelta(t, 100*inputRate*tc.factor, cost.TotalCost, 1e-15)
		}
	}
}
