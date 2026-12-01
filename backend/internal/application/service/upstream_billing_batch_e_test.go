//go:build unit

package service

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Upstream #8639: native speed=fast on Fable/Mythos 5.2 bills at 2x Standard.
func TestClaude52FastTierBilling(t *testing.T) {
	svc := newTestBillingService()
	tokens := UsageTokens{InputTokens: 1_000_000, OutputTokens: 1_000_000, CacheReadTokens: 1_000_000, CacheCreationTokens: 2_000_000, CacheCreation5mTokens: 1_000_000, CacheCreation1hTokens: 1_000_000}
	for _, model := range []string{"claude-fable-5-2", "claude-mythos-5-2", "claude-fable-5-2-20261109"} {
		for tier, multiplier := range map[string]float64{"": 1, "fast": 2} {
			cost, err := svc.CalculateCostWithServiceTier(model, tokens, 1, tier)
			require.NoError(t, err)
			require.InDelta(t, 8*multiplier, cost.InputCost, 1e-10)
			require.InDelta(t, 40*multiplier, cost.OutputCost, 1e-10)
			require.InDelta(t, 26*multiplier, cost.CacheCreationCost, 1e-10)
			require.InDelta(t, .2*multiplier, cost.CacheReadCost, 1e-10)
		}
	}
}

func TestAnthropicSpeedServiceTierEligibility(t *testing.T) {
	native := &Account{Platform: PlatformAnthropic}
	for _, model := range []string{"claude-fable-5-2", "claude-mythos-5-2", "claude-opus-5", "claude-opus-4-8"} {
		require.NotNil(t, anthropicSpeedServiceTier(native, "fast", model), model)
		require.Nil(t, anthropicSpeedServiceTier(native, "standard", model))
		require.Nil(t, anthropicSpeedServiceTier(native, "", model))
		require.Nil(t, anthropicSpeedServiceTier(&Account{Platform: PlatformAnthropic, Type: AccountTypeBedrock}, "fast", model))
		require.Nil(t, anthropicSpeedServiceTier(&Account{Platform: PlatformAntigravity}, "fast", model))
	}
	for _, model := range []string{"claude-fable-5", "claude-fable-5-1", "claude-fable-5-20", "claude-mythos-5-20", "claude-opus-4-5", "claude-opus-4-7", "claude-sonnet-5"} {
		require.Nil(t, anthropicSpeedServiceTier(native, "fast", model), model)
	}
}

func TestParseGatewayRequestReadsAnthropicSpeed(t *testing.T) {
	parsed, err := ParseGatewayRequest(NewRequestBodyRef([]byte(`{"model":"claude-fable-5-2","speed":" FAST ","messages":[]}`)), "")
	require.NoError(t, err)
	require.Equal(t, "fast", parsed.Speed)

	parsed, err = ParseGatewayRequest(NewRequestBodyRef([]byte(`{"model":"claude-fable-5-2","speed":1,"messages":[]}`)), "")
	require.NoError(t, err)
	require.Empty(t, parsed.Speed)
}

func TestAttachAnthropicSpeedServiceTier(t *testing.T) {
	native := &Account{Platform: PlatformAnthropic}
	parsed := &ParsedRequest{Model: "alias", Speed: "fast"}

	observer := &upstreamResponseModelObserver{}
	observer.ObserveAnthropic([]byte(`{"type":"message_start","message":{"model":"claude-fable-5-2","usage":{"speed":"fast"}}}`))
	observer.ObserveAnthropic([]byte(`{"type":"message_delta","usage":{"speed":"standard"}}`))
	result := &ForwardResult{UpstreamModel: "claude-fable-5-2"}
	attachAnthropicSpeedServiceTier(result, native, parsed, observer)
	require.NotNil(t, result.ServiceTier)
	require.Equal(t, "fast", *result.ServiceTier)
	require.Equal(t, "fast", result.UpstreamResponseServiceTier, "model-free frames are not inspected")
	applyForwardServiceTierBillingResolution(native, result)
	require.NotNil(t, result.ServiceTier)

	// The mapped upstream model decides eligibility, not the client alias.
	unmapped := &ForwardResult{}
	attachAnthropicSpeedServiceTier(unmapped, native, parsed, observer)
	require.Nil(t, unmapped.ServiceTier)

	// usage.speed=standard lowers the bill; nothing may raise it.
	observer = &upstreamResponseModelObserver{}
	observer.ObserveAnthropic([]byte(`{"model":"claude-fable-5-2","usage":{"speed":"standard"}}`))
	downgraded := &ForwardResult{UpstreamModel: "claude-fable-5-2"}
	attachAnthropicSpeedServiceTier(downgraded, native, parsed, observer)
	require.Equal(t, "standard", downgraded.UpstreamResponseServiceTier)
	applyForwardServiceTierBillingResolution(native, downgraded)
	require.Nil(t, downgraded.ServiceTier)

	standardRequest := &ForwardResult{UpstreamModel: "claude-fable-5-2", UpstreamResponseServiceTier: "fast"}
	applyForwardServiceTierBillingResolution(native, standardRequest)
	require.Nil(t, standardRequest.ServiceTier)

	// Conflicting declarations are ignored and keep the requested tier.
	observer = &upstreamResponseModelObserver{}
	observer.ObserveAnthropic([]byte(`{"model":"claude-fable-5-2","usage":{"speed":"standard"}}`))
	observer.ObserveAnthropic([]byte(`{"model":"claude-fable-5-2","usage":{"speed":"fast"}}`))
	require.Empty(t, observer.ServiceTier())
}

// Upstream #8812: forced Ultrafast reaches HTTP bodies and WS frames, and
// unsupported models fall back to the Fast flag or the client value.
func TestOpenAIGroupForcedUltrafastRewritesBodyAndWSFrame(t *testing.T) {
	svc := &OpenAIGatewayService{}
	account := &Account{Platform: PlatformOpenAI}
	group := &Group{ID: 1, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, ForceOpenAIUltrafast: true}
	ctx := context.WithValue(context.Background(), ctxkey.Group, group)

	for _, model := range []string{"gpt-6-astra", "gpt-6.1-sol"} {
		body, err := svc.applyOpenAIFastPolicyToBody(ctx, account, model, []byte(`{"model":"`+model+`","service_tier":"flex"}`))
		require.NoError(t, err)
		require.Equal(t, OpenAIFastTierUltrafast, gjson.GetBytes(body, "service_tier").String(), model)

		frame, blocked, err := svc.applyOpenAIFastPolicyToWSResponseCreate(ctx, account, model, []byte(`{"type":"response.create","model":"`+model+`"}`))
		require.NoError(t, err)
		require.Nil(t, blocked)
		require.Equal(t, OpenAIFastTierUltrafast, gjson.GetBytes(frame, "service_tier").String(), model)
	}

	body, err := svc.applyOpenAIFastPolicyToBody(ctx, account, "gpt-5.1", []byte(`{"model":"gpt-5.1"}`))
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(body, "service_tier").Exists(), "ultrafast-only group leaves unsupported models to the client")

	frame, _, err := svc.applyOpenAIFastPolicyToWSResponseCreate(ctx, account, "gpt-6-astra", []byte(`{"type":"session.update"}`))
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(frame, "service_tier").Exists())
}

// Upstream #8355. Coding Plan aliases use the official USD API rates as proxy
// billing defaults. Source: https://platform.kimi.ai/docs/pricing/chat.
func TestKimiK31BundledPricing(t *testing.T) {
	cfg := &config.Config{}
	cfg.Pricing.FallbackFile = filepath.Join("..", "..", "..", "resources", "model-pricing", "model_prices_and_context_window.json")
	svc := &PricingService{cfg: cfg}
	data, _, err := svc.buildPricingData([]byte(`{"unrelated-model":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002,"mode":"chat","litellm_provider":"test"}}`), true)
	require.NoError(t, err)
	svc.pricingData = data
	billing := NewBillingService(cfg, svc)
	for _, tt := range []struct {
		model                  string
		input, output, write1h float64
	}{
		{"k3.1-pro", 2e-6, 10e-6, 4e-6},
		{"k3.1-pro-highspeed", 4e-6, 20e-6, 8e-6},
	} {
		t.Run(tt.model, func(t *testing.T) {
			pricing, err := billing.GetModelPricing(tt.model)
			require.NoError(t, err)
			require.InDelta(t, tt.input, pricing.InputPricePerToken, 1e-12)
			require.InDelta(t, tt.output, pricing.OutputPricePerToken, 1e-12)
			require.InDelta(t, 0.2e-6, pricing.CacheReadPricePerToken, 1e-12)
			require.InDelta(t, tt.input, pricing.CacheCreation5mPrice, 1e-12)
			require.InDelta(t, tt.write1h, pricing.CacheCreation1hPrice, 1e-12)
			require.True(t, pricing.SupportsCacheBreakdown)
			cost, err := billing.CalculateCost(tt.model, UsageTokens{
				InputTokens: 1000, OutputTokens: 100, CacheReadTokens: 400,
				CacheCreationTokens: 500, CacheCreation5mTokens: 200, CacheCreation1hTokens: 300,
			}, 1)
			require.NoError(t, err)
			require.InDelta(t, 1200*tt.input+100*tt.output+400*0.2e-6+300*tt.write1h, cost.TotalCost, 1e-12)
			customInput := 7e-6
			custom, err := billing.GetModelPricingWithChannel(tt.model, &ChannelModelPricing{InputPrice: &customInput})
			require.NoError(t, err)
			require.InDelta(t, customInput, custom.InputPricePerToken, 1e-12)
			require.InDelta(t, tt.write1h, custom.CacheCreation1hPrice, 1e-12)
		})
	}
}

func TestKimiK31RemotePricingOverridesBundledDefaults(t *testing.T) {
	cfg := &config.Config{}
	cfg.Pricing.FallbackFile = filepath.Join("..", "..", "..", "resources", "model-pricing", "model_prices_and_context_window.json")
	svc := &PricingService{cfg: cfg}
	for _, model := range []string{"k3.1-pro", "k3.1-pro-highspeed"} {
		remote, err := json.Marshal(map[string]any{model: map[string]any{
			"input_cost_per_token": 9e-6, "output_cost_per_token": 19e-6,
			"litellm_provider": "moonshot", "mode": "chat",
		}})
		require.NoError(t, err)
		data, _, err := svc.buildPricingData(remote, true)
		require.NoError(t, err)
		require.InDelta(t, 9e-6, data[model].InputCostPerToken, 1e-12)
		require.InDelta(t, 19e-6, data[model].OutputCostPerToken, 1e-12)
	}
}
