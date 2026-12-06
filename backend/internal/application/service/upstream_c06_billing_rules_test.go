//go:build unit

package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChannelImagePriceOverrides_DefaultKeepsLegacyContract(t *testing.T) {
	catalog := func() *ModelPricing {
		return &ModelPricing{InputPricePerToken: 1e-6, ImageInputPricePerToken: 4e-6, ImageOutputPricePerToken: 40e-6}
	}
	legacy := catalog()
	appbilling.ApplyChannelImagePriceOverrides(&ChannelModelPricing{InputPrice: testutil.TestPtrFloat64(2e-6)}, legacy)
	require.Zero(t, legacy.ImageOutputPricePerToken)
	require.True(t, legacy.ImageOutputPriceExplicit)
	require.Zero(t, legacy.ImageInputPricePerToken)

	inherited := catalog()
	appbilling.ApplyChannelImagePriceOverrides(&ChannelModelPricing{InheritCatalogImagePrices: true}, inherited)
	require.InDelta(t, 40e-6, inherited.ImageOutputPricePerToken, 1e-15)
	require.False(t, inherited.ImageOutputPriceExplicit)
	require.InDelta(t, 4e-6, inherited.ImageInputPricePerToken, 1e-15)

	explicit := catalog()
	appbilling.ApplyChannelImagePriceOverrides(&ChannelModelPricing{InheritCatalogImagePrices: true, ImageOutputPrice: testutil.TestPtrFloat64(0), ImageInputPrice: testutil.TestPtrFloat64(3e-6)}, explicit)
	require.Zero(t, explicit.ImageOutputPricePerToken)
	require.True(t, explicit.ImageOutputPriceExplicit)
	require.InDelta(t, 3e-6, explicit.ImageInputPricePerToken, 1e-15)
}

func TestChannelImagePriceOverrides_IntervalHonorsOptIn(t *testing.T) {
	base := &ModelPricing{InputPricePerToken: 1e-6, ImageOutputPricePerToken: 40e-6}
	iv := &PricingInterval{InputPrice: testutil.TestPtrFloat64(2e-6)}
	legacy := appbilling.IntervalToModelPricing(iv, false, &ChannelModelPricing{}, base)
	require.Zero(t, legacy.ImageOutputPricePerToken)
	require.True(t, legacy.ImageOutputPriceExplicit)

	inherited := appbilling.IntervalToModelPricing(iv, false, &ChannelModelPricing{InheritCatalogImagePrices: true}, base)
	require.InDelta(t, 40e-6, inherited.ImageOutputPricePerToken, 1e-15)
}

func TestGetModelPricingWithChannel_DefaultImageCostUnchanged(t *testing.T) {
	bs := newTestBillingService()
	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 100, ImageOutputTokens: 500}
	channel := &ChannelModelPricing{InputPrice: testutil.TestPtrFloat64(2e-6), OutputPrice: testutil.TestPtrFloat64(8e-6)}
	pricing, err := bs.GetModelPricingWithChannel("claude-sonnet-4", channel)
	require.NoError(t, err)
	cost := bs.ComputeTokenBreakdown(pricing, tokens, 1, nil, "", false)
	require.InDelta(t, 1000*2e-6, cost.InputCost, 1e-12)
	require.Zero(t, cost.ImageOutputCost)
}

func newOverridePricingService(t *testing.T) (*PricingService, string, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{}
	svc := appbilling.NewPricingService(cfg, nil)
	cfg.Pricing.DataDir = dir
	cfg.Pricing.FallbackFile = filepath.Join(dir, "fallback.json")
	cfg.Pricing.OverrideFile = filepath.Join(dir, "override.json")
	testutil.WritePricingFile(t, cfg.Pricing.FallbackFile, `{"fallback-only":{"input_cost_per_token":0.000003,"output_cost_per_token":0.000004}}`)
	testutil.WritePricingFile(t, svc.GetPricingFilePath(), `{
		"catalog-model":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002,"cache_read_input_token_cost":0.0000001,"litellm_provider":"test"},
		"deepseek-flash":{"input_cost_per_token":0.00000015,"output_cost_per_token":0.0000006,"cache_read_input_token_cost":0.000000003,"litellm_provider":"deepseek"}
	}`)
	return svc, cfg.Pricing.OverrideFile, svc.GetPricingFilePath()
}

func TestDeepSeekOverridePricesSkipOfficialDefaultsAndPeak(t *testing.T) {
	svc, overrideFile, cacheFile := newOverridePricingService(t)
	testutil.WritePricingFile(t, overrideFile, `{"deepseek-flash":{"input_cost_per_token":0.000001,"cache_read_input_token_cost":0}}`)
	require.NoError(t, svc.LoadPricingData(cacheFile))
	bs := appbilling.NewBillingService(&config.Config{}, svc)
	resolver := appbilling.NewModelPricingResolver(nil, bs)
	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	peak := time.Date(2026, 9, 14, 6, 0, 0, 0, time.UTC)
	cost, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-flash", Tokens: tokens,
		RateMultiplier: 1, Resolver: resolver, PricingAt: peak,
	})
	require.NoError(t, err)
	require.InDelta(t, 1000*1e-6, cost.InputCost, 1e-12)
	require.InDelta(t, 500*appbilling.DeepseekFlashOffPeakOutputPrice*2, cost.OutputCost, 1e-12)
	require.Zero(t, cost.CacheReadCost)
}

func TestReasoningEffortPolicyCapsAnthropicOutputConfigEffort(t *testing.T) {
	body := []byte(`{"model":"claude-fable-5-1","output_config":{"effort":"max"}}`)
	got, changed, err := gatewaycore.ApplyOpenAIReasoningEffortPolicy(body, "high", nil, "")
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "high", gjson.GetBytes(got, "output_config.effort").String())

	_, _, err = gatewaycore.ApplyOpenAIReasoningEffortPolicy(body, "high", nil, ReasoningEffortOverLimitDeny)
	require.Error(t, err)

	untouched := []byte(`{"model":"claude-fable-5-1","thinking":{"type":"enabled","budget_tokens":2048}}`)
	got, changed, err = gatewaycore.ApplyOpenAIReasoningEffortPolicy(untouched, "low", nil, "")
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, untouched, got)
}

func TestCodexManifestFallbackAdvertisesUltrafastOnlyForUltrafastModels(t *testing.T) {
	require.JSONEq(t, `[{"id":"priority","name":"Fast","description":"Priority processing for lower latency."},{"id":"ultrafast","name":"Ultrafast","description":"Ultra-low latency processing."}]`,
		string(gatewaycore.CodexManifestFallbackServiceTiers("gpt-6-astra")))
	require.JSONEq(t, `[{"id":"priority","name":"Fast","description":"Priority processing for lower latency."}]`,
		string(gatewaycore.CodexManifestFallbackServiceTiers("gpt-5.6")))
}
