//go:build unit

package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChannelImagePriceOverrides_DefaultKeepsLegacyContract(t *testing.T) {
	catalog := func() *ModelPricing {
		return &ModelPricing{InputPricePerToken: 1e-6, ImageInputPricePerToken: 4e-6, ImageOutputPricePerToken: 40e-6}
	}
	legacy := catalog()
	applyChannelImagePriceOverrides(&ChannelModelPricing{InputPrice: testPtrFloat64(2e-6)}, legacy)
	require.Zero(t, legacy.ImageOutputPricePerToken)
	require.True(t, legacy.ImageOutputPriceExplicit)
	require.Zero(t, legacy.ImageInputPricePerToken)

	inherited := catalog()
	applyChannelImagePriceOverrides(&ChannelModelPricing{InheritCatalogImagePrices: true}, inherited)
	require.InDelta(t, 40e-6, inherited.ImageOutputPricePerToken, 1e-15)
	require.False(t, inherited.ImageOutputPriceExplicit)
	require.InDelta(t, 4e-6, inherited.ImageInputPricePerToken, 1e-15)

	explicit := catalog()
	applyChannelImagePriceOverrides(&ChannelModelPricing{InheritCatalogImagePrices: true, ImageOutputPrice: testPtrFloat64(0), ImageInputPrice: testPtrFloat64(3e-6)}, explicit)
	require.Zero(t, explicit.ImageOutputPricePerToken)
	require.True(t, explicit.ImageOutputPriceExplicit)
	require.InDelta(t, 3e-6, explicit.ImageInputPricePerToken, 1e-15)
}

func TestChannelImagePriceOverrides_IntervalHonorsOptIn(t *testing.T) {
	base := &ModelPricing{InputPricePerToken: 1e-6, ImageOutputPricePerToken: 40e-6}
	iv := &PricingInterval{InputPrice: testPtrFloat64(2e-6)}
	legacy := intervalToModelPricing(iv, false, &ChannelModelPricing{}, base)
	require.Zero(t, legacy.ImageOutputPricePerToken)
	require.True(t, legacy.ImageOutputPriceExplicit)

	inherited := intervalToModelPricing(iv, false, &ChannelModelPricing{InheritCatalogImagePrices: true}, base)
	require.InDelta(t, 40e-6, inherited.ImageOutputPricePerToken, 1e-15)
}

func TestGetModelPricingWithChannel_DefaultImageCostUnchanged(t *testing.T) {
	bs := newTestBillingService()
	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 100, ImageOutputTokens: 500}
	channel := &ChannelModelPricing{InputPrice: testPtrFloat64(2e-6), OutputPrice: testPtrFloat64(8e-6)}
	pricing, err := bs.GetModelPricingWithChannel("claude-sonnet-4", channel)
	require.NoError(t, err)
	cost := bs.computeTokenBreakdown(pricing, tokens, 1, nil, "", false)
	require.InDelta(t, 1000*2e-6, cost.InputCost, 1e-12)
	require.Zero(t, cost.ImageOutputCost)
}

func writePricingFile(t *testing.T, path, body string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
}

func newOverridePricingService(t *testing.T) (*PricingService, string, string) {
	t.Helper()
	dir := t.TempDir()
	svc := NewPricingService(&config.Config{}, nil)
	svc.cfg.Pricing.DataDir = dir
	svc.cfg.Pricing.FallbackFile = filepath.Join(dir, "fallback.json")
	svc.cfg.Pricing.OverrideFile = filepath.Join(dir, "override.json")
	writePricingFile(t, svc.cfg.Pricing.FallbackFile, `{"fallback-only":{"input_cost_per_token":0.000003,"output_cost_per_token":0.000004}}`)
	writePricingFile(t, svc.getPricingFilePath(), `{
		"catalog-model":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002,"cache_read_input_token_cost":0.0000001,"litellm_provider":"test"},
		"deepseek-flash":{"input_cost_per_token":0.00000015,"output_cost_per_token":0.0000006,"cache_read_input_token_cost":0.000000003,"litellm_provider":"deepseek"}
	}`)
	return svc, svc.cfg.Pricing.OverrideFile, svc.getPricingFilePath()
}

func TestPricingOverrideFile_ShallowMergeAndOverrideOnlyModels(t *testing.T) {
	svc, overrideFile, cacheFile := newOverridePricingService(t)
	writePricingFile(t, overrideFile, `{
		"catalog-model":{"input_cost_per_token":0.000005,"cache_read_input_token_cost":null},
		"fallback-only":{"output_cost_per_token":0.000009},
		"override-only":{"input_cost_per_token":0.000007,"output_cost_per_token":0.000008},
		"typo-model":{"input_cost_per_token":null}
	}`)
	require.NoError(t, svc.loadPricingData(cacheFile))

	p := svc.GetModelPricing("catalog-model")
	require.NotNil(t, p)
	require.InDelta(t, 5e-6, p.InputCostPerToken, 1e-15)
	require.InDelta(t, 2e-6, p.OutputCostPerToken, 1e-15)
	require.Zero(t, p.CacheReadInputTokenCost)
	require.Equal(t, tokenPriceOverrides{input: true}, p.priceOverrides)

	fb := svc.pricingData["fallback-only"]
	require.NotNil(t, fb)
	require.InDelta(t, 9e-6, fb.OutputCostPerToken, 1e-15)
	require.InDelta(t, 3e-6, fb.InputCostPerToken, 1e-15)

	only := svc.pricingData["override-only"]
	require.NotNil(t, only)
	require.InDelta(t, 7e-6, only.InputCostPerToken, 1e-15)
	require.Nil(t, svc.pricingData["typo-model"])
}

func TestPricingOverrideFile_UnsetKeepsCatalogIdentical(t *testing.T) {
	svc, _, cacheFile := newOverridePricingService(t)
	svc.cfg.Pricing.OverrideFile = ""
	require.NoError(t, svc.loadPricingData(cacheFile))
	p := svc.GetModelPricing("catalog-model")
	require.InDelta(t, 1e-6, p.InputCostPerToken, 1e-15)
	require.InDelta(t, 1e-7, p.CacheReadInputTokenCost, 1e-15)
	require.Equal(t, tokenPriceOverrides{}, p.priceOverrides)
}

func TestPricingOverrideFile_HotReloadByContentHash(t *testing.T) {
	svc, overrideFile, cacheFile := newOverridePricingService(t)
	writePricingFile(t, overrideFile, `{"catalog-model":{"input_cost_per_token":0.000005}}`)
	require.NoError(t, svc.loadPricingData(cacheFile))
	require.InDelta(t, 5e-6, svc.GetModelPricing("catalog-model").InputCostPerToken, 1e-15)

	before := svc.pricingData
	svc.reloadIfCustomFilesChanged()
	require.Equal(t, len(before), len(svc.pricingData))

	writePricingFile(t, overrideFile, `{"catalog-model":{"input_cost_per_token":0.000006}}`)
	svc.reloadIfCustomFilesChanged()
	require.InDelta(t, 6e-6, svc.GetModelPricing("catalog-model").InputCostPerToken, 1e-15)

	writePricingFile(t, overrideFile, `{not json`)
	svc.reloadIfCustomFilesChanged()
	require.InDelta(t, 6e-6, svc.GetModelPricing("catalog-model").InputCostPerToken, 1e-15, "invalid override keeps current data")

	require.NoError(t, os.Remove(overrideFile))
	svc.reloadIfCustomFilesChanged()
	require.InDelta(t, 1e-6, svc.GetModelPricing("catalog-model").InputCostPerToken, 1e-15, "removed override clears the layer")
}

func TestPricingDeriveLongContextFromCatalog_OptIn(t *testing.T) {
	body := []byte(`{
		"ladder":{"input_cost_per_token":0.000002,"output_cost_per_token":0.00001,
			"input_cost_per_token_above_200k_tokens":0.000004,"output_cost_per_token_above_200k_tokens":0.000015,
			"input_cost_per_token_above_500k_tokens":0.000008},
		"explicit":{"input_cost_per_token":0.000002,"output_cost_per_token":0.00001,"long_context_input_token_threshold":0,
			"input_cost_per_token_above_200k_tokens":0.000004},
		"flat":{"input_cost_per_token":0.000002,"output_cost_per_token":0.00001,"input_cost_per_token_above_200k_tokens":0.000002}
	}`)
	off := &PricingService{cfg: &config.Config{}}
	data, err := off.parsePricingData(body)
	require.NoError(t, err)
	require.Zero(t, data["ladder"].LongContextInputTokenThreshold, "default keeps current billing")

	on := &PricingService{cfg: &config.Config{}}
	on.cfg.Pricing.DeriveLongContextFromCatalog = true
	data, err = on.parsePricingData(body)
	require.NoError(t, err)
	require.Equal(t, 200000, data["ladder"].LongContextInputTokenThreshold)
	require.InDelta(t, 2.0, data["ladder"].LongContextInputCostMultiplier, 1e-12)
	require.InDelta(t, 1.5, data["ladder"].LongContextOutputCostMultiplier, 1e-12)
	require.Zero(t, data["explicit"].LongContextInputTokenThreshold)
	require.Zero(t, data["flat"].LongContextInputTokenThreshold)
}

func TestDeepSeekOverridePricesSkipOfficialDefaultsAndPeak(t *testing.T) {
	svc, overrideFile, cacheFile := newOverridePricingService(t)
	writePricingFile(t, overrideFile, `{"deepseek-flash":{"input_cost_per_token":0.000001,"cache_read_input_token_cost":0}}`)
	require.NoError(t, svc.loadPricingData(cacheFile))
	bs := NewBillingService(&config.Config{}, svc)
	resolver := NewModelPricingResolver(nil, bs)
	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	peak := time.Date(2026, 9, 14, 6, 0, 0, 0, time.UTC)
	cost, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-flash", Tokens: tokens,
		RateMultiplier: 1, Resolver: resolver, PricingAt: peak,
	})
	require.NoError(t, err)
	require.InDelta(t, 1000*1e-6, cost.InputCost, 1e-12)
	require.InDelta(t, 500*deepseekFlashOffPeakOutputPrice*2, cost.OutputCost, 1e-12)
	require.Zero(t, cost.CacheReadCost)
}

func TestDeepSeekWithoutOverrideKeepsOfficialPeakPricing(t *testing.T) {
	svc, _, cacheFile := newOverridePricingService(t)
	svc.cfg.Pricing.OverrideFile = ""
	require.NoError(t, svc.loadPricingData(cacheFile))
	bs := NewBillingService(&config.Config{}, svc)
	resolver := NewModelPricingResolver(nil, bs)
	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	peak := time.Date(2026, 9, 14, 6, 0, 0, 0, time.UTC)
	cost, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-flash", Tokens: tokens,
		RateMultiplier: 1, Resolver: resolver, PricingAt: peak,
	})
	require.NoError(t, err)
	require.InDelta(t, 1000*deepseekFlashOffPeakInputPrice*2, cost.InputCost, 1e-12)
	require.InDelta(t, 1000*deepseekFlashOffPeakCacheRead*2, cost.CacheReadCost, 1e-12)
}

func BenchmarkPricingBuildWithOverride(b *testing.B) {
	dir := b.TempDir()
	svc := NewPricingService(&config.Config{}, nil)
	svc.cfg.Pricing.DataDir = dir
	svc.cfg.Pricing.OverrideFile = filepath.Join(dir, "override.json")
	body, err := os.ReadFile("../../../resources/model-pricing/model_prices_and_context_window.json")
	if err != nil {
		b.Skip(err)
	}
	if err := os.WriteFile(svc.cfg.Pricing.OverrideFile, []byte(`{"gpt-4o":{"input_cost_per_token":0.000001}}`), 0o644); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := svc.buildPricingData(body, false); err != nil {
			b.Fatal(err)
		}
	}
}

func TestReasoningEffortPolicyCapsAnthropicOutputConfigEffort(t *testing.T) {
	body := []byte(`{"model":"claude-fable-5-1","output_config":{"effort":"max"}}`)
	got, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "high", nil, "")
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "high", gjson.GetBytes(got, "output_config.effort").String())

	_, _, err = ApplyOpenAIReasoningEffortPolicy(body, "high", nil, ReasoningEffortOverLimitDeny)
	require.Error(t, err)

	untouched := []byte(`{"model":"claude-fable-5-1","thinking":{"type":"enabled","budget_tokens":2048}}`)
	got, changed, err = ApplyOpenAIReasoningEffortPolicy(untouched, "low", nil, "")
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, untouched, got)
}

func TestCodexManifestFallbackAdvertisesUltrafastOnlyForUltrafastModels(t *testing.T) {
	require.JSONEq(t, `[{"id":"priority","name":"Fast","description":"Priority processing for lower latency."},{"id":"ultrafast","name":"Ultrafast","description":"Ultra-low latency processing."}]`,
		string(codexManifestFallbackServiceTiers("gpt-6-astra")))
	require.JSONEq(t, `[{"id":"priority","name":"Fast","description":"Priority processing for lower latency."}]`,
		string(codexManifestFallbackServiceTiers("gpt-5.6")))
}

func TestCorrectCatalogPricingPreservingOverridesKeepsOnlyPatchedFields(t *testing.T) {
	svc := &PricingService{cfg: &config.Config{}}
	svc.cfg.Pricing.RemoteURL = "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json"
	data := map[string]*LiteLLMModelPricing{
		"gemini-3.7-flash": {
			LiteLLMProvider:             "gemini",
			InputCostPerToken:           0.75e-6,
			OutputCostPerToken:          3.75e-6,
			CacheReadInputTokenCost:     0.075e-6,
			CacheCreationInputTokenCost: 9e-6,
		},
	}
	overrides := map[string]json.RawMessage{"gemini-3.7-flash": json.RawMessage(`{"cache_creation_input_token_cost":0.000009}`)}

	svc.correctCatalogPricingPreservingOverrides(data, overrides)

	p := data["gemini-3.7-flash"]
	require.InDelta(t, 1.5e-6, p.InputCostPerToken, 1e-15)
	require.InDelta(t, 7.5e-6, p.OutputCostPerToken, 1e-15)
	require.InDelta(t, 0.15e-6, p.CacheReadInputTokenCost, 1e-15)
	require.InDelta(t, 9e-6, p.CacheCreationInputTokenCost, 1e-15)
}

func TestParsePricingPrecorrectsOverriddenCatalogEntries(t *testing.T) {
	svc := &PricingService{cfg: &config.Config{}}
	svc.cfg.Pricing.RemoteURL = "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json"
	body := []byte(`{"gemini-3.7-flash":{"litellm_provider":"gemini","input_cost_per_token":7.5e-7,"output_cost_per_token":3.75e-6,"cache_read_input_token_cost":7.5e-8}}`)
	overrides := map[string]json.RawMessage{"gemini-3.7-flash": json.RawMessage(`{"input_cost_per_token":0.000002}`)}

	data, err := svc.parsePricingDataWithOverrides(body, overrides, true)
	require.NoError(t, err)
	svc.correctCatalogPricingPreservingOverrides(data, overrides)

	p := data["gemini-3.7-flash"]
	require.InDelta(t, 2e-6, p.InputCostPerToken, 1e-15)
	require.InDelta(t, 7.5e-6, p.OutputCostPerToken, 1e-15)
	require.InDelta(t, 0.15e-6, p.CacheReadInputTokenCost, 1e-15)
	require.Equal(t, tokenPriceOverrides{input: true}, p.priceOverrides)
}
