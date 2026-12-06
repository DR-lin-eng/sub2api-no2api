//go:build unit

package accounts

import (
	"context"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Upstream #8639: native speed=fast on Fable/Mythos 5.2 bills at 2x Standard.
func TestClaude52FastTierBilling(t *testing.T) {
	svc := newTestBillingService()
	tokens := domain.UsageTokens{InputTokens: 1_000_000, OutputTokens: 1_000_000, CacheReadTokens: 1_000_000, CacheCreationTokens: 2_000_000, CacheCreation5mTokens: 1_000_000, CacheCreation1hTokens: 1_000_000}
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
	native := &domain.Account{Platform: domain.PlatformAnthropic}
	for _, model := range []string{"claude-fable-5-2", "claude-mythos-5-2", "claude-opus-5", "claude-opus-4-8"} {
		require.NotNil(t, gatewaycore.AnthropicSpeedServiceTier(native, "fast", model), model)
		require.Nil(t, gatewaycore.AnthropicSpeedServiceTier(native, "standard", model))
		require.Nil(t, gatewaycore.AnthropicSpeedServiceTier(native, "", model))
		require.Nil(t, gatewaycore.AnthropicSpeedServiceTier(&domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeBedrock}, "fast", model))
		require.Nil(t, gatewaycore.AnthropicSpeedServiceTier(&domain.Account{Platform: domain.PlatformAntigravity}, "fast", model))
	}
	for _, model := range []string{"claude-fable-5", "claude-fable-5-1", "claude-fable-5-20", "claude-mythos-5-20", "claude-opus-4-5", "claude-opus-4-7", "claude-sonnet-5"} {
		require.Nil(t, gatewaycore.AnthropicSpeedServiceTier(native, "fast", model), model)
	}
}

func TestParseGatewayRequestReadsAnthropicSpeed(t *testing.T) {
	parsed, err := gatewayprotocol.ParseGatewayRequest(gatewayprotocol.NewRequestBodyRef([]byte(`{"model":"claude-fable-5-2","speed":" FAST ","messages":[]}`)), "")
	require.NoError(t, err)
	require.Equal(t, "fast", parsed.Speed)

	parsed, err = gatewayprotocol.ParseGatewayRequest(gatewayprotocol.NewRequestBodyRef([]byte(`{"model":"claude-fable-5-2","speed":1,"messages":[]}`)), "")
	require.NoError(t, err)
	require.Empty(t, parsed.Speed)
}

func TestAttachAnthropicSpeedServiceTier(t *testing.T) {
	native := &domain.Account{Platform: domain.PlatformAnthropic}
	parsed := &gatewayprotocol.ParsedRequest{Model: "alias", Speed: "fast"}

	observer := &gatewayprotocol.UpstreamResponseModelObserver{}
	observer.ObserveAnthropic([]byte(`{"type":"message_start","message":{"model":"claude-fable-5-2","usage":{"speed":"fast"}}}`))
	observer.ObserveAnthropic([]byte(`{"type":"message_delta","usage":{"speed":"standard"}}`))
	result := &domain.ForwardResult{UpstreamModel: "claude-fable-5-2"}
	gatewaycore.AttachAnthropicSpeedServiceTier(result, native, parsed, observer)
	require.NotNil(t, result.ServiceTier)
	require.Equal(t, "fast", *result.ServiceTier)
	require.Equal(t, "fast", result.UpstreamResponseServiceTier, "model-free frames are not inspected")
	gatewaycore.ApplyForwardServiceTierBillingResolution(native, result)
	require.NotNil(t, result.ServiceTier)

	// The mapped upstream model decides eligibility, not the client alias.
	unmapped := &domain.ForwardResult{}
	gatewaycore.AttachAnthropicSpeedServiceTier(unmapped, native, parsed, observer)
	require.Nil(t, unmapped.ServiceTier)

	// usage.speed=standard lowers the bill; nothing may raise it.
	observer = &gatewayprotocol.UpstreamResponseModelObserver{}
	observer.ObserveAnthropic([]byte(`{"model":"claude-fable-5-2","usage":{"speed":"standard"}}`))
	downgraded := &domain.ForwardResult{UpstreamModel: "claude-fable-5-2"}
	gatewaycore.AttachAnthropicSpeedServiceTier(downgraded, native, parsed, observer)
	require.Equal(t, "standard", downgraded.UpstreamResponseServiceTier)
	gatewaycore.ApplyForwardServiceTierBillingResolution(native, downgraded)
	require.Nil(t, downgraded.ServiceTier)

	standardRequest := &domain.ForwardResult{UpstreamModel: "claude-fable-5-2", UpstreamResponseServiceTier: "fast"}
	gatewaycore.ApplyForwardServiceTierBillingResolution(native, standardRequest)
	require.Nil(t, standardRequest.ServiceTier)

	// Conflicting declarations are ignored and keep the requested tier.
	observer = &gatewayprotocol.UpstreamResponseModelObserver{}
	observer.ObserveAnthropic([]byte(`{"model":"claude-fable-5-2","usage":{"speed":"standard"}}`))
	observer.ObserveAnthropic([]byte(`{"model":"claude-fable-5-2","usage":{"speed":"fast"}}`))
	require.Empty(t, observer.ServiceTier())
}

// Upstream #8812: forced Ultrafast reaches HTTP bodies and WS frames, and
// unsupported models fall back to the Fast flag or the client value.
func TestOpenAIGroupForcedUltrafastRewritesBodyAndWSFrame(t *testing.T) {
	svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})
	account := &domain.Account{Platform: domain.PlatformOpenAI}
	group := &domain.Group{ID: 1, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, Hydrated: true, ForceOpenAIUltrafast: true}
	ctx := context.WithValue(context.Background(), ctxkey.Group, group)

	for _, model := range []string{"gpt-6-astra", "gpt-6.1-sol"} {
		body, err := svc.ApplyOpenAIFastPolicyToBody(ctx, account, model, []byte(`{"model":"`+model+`","service_tier":"flex"}`))
		require.NoError(t, err)
		require.Equal(t, appsettings.OpenAIFastTierUltrafast, gjson.GetBytes(body, "service_tier").String(), model)

		frame, blocked, err := svc.ApplyOpenAIFastPolicyToWSResponseCreate(ctx, account, model, []byte(`{"type":"response.create","model":"`+model+`"}`))
		require.NoError(t, err)
		require.Nil(t, blocked)
		require.Equal(t, appsettings.OpenAIFastTierUltrafast, gjson.GetBytes(frame, "service_tier").String(), model)
	}

	body, err := svc.ApplyOpenAIFastPolicyToBody(ctx, account, "gpt-5.1", []byte(`{"model":"gpt-5.1"}`))
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(body, "service_tier").Exists(), "ultrafast-only group leaves unsupported models to the client")

	frame, _, err := svc.ApplyOpenAIFastPolicyToWSResponseCreate(ctx, account, "gpt-6-astra", []byte(`{"type":"session.update"}`))
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(frame, "service_tier").Exists())
}
