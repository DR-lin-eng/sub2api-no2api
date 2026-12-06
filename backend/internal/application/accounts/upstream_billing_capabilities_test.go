//go:build unit

package accounts

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChannelServiceTierMultiplierOverride(t *testing.T) {
	svc := newTestBillingService()
	fast, flex := 1.5, 0.8
	pricing := &domain.ModelPricing{
		InputPricePerToken:         1e-6,
		InputPricePerTokenPriority: 4e-6,
		OutputPricePerToken:        2e-6,
	}
	tokens := domain.UsageTokens{InputTokens: 1000, OutputTokens: 1000}

	base := svc.ComputeTokenBreakdown(pricing, tokens, 1.0, nil, "priority", false)
	appbilling.ApplyChannelServiceTierMultipliers(pricing, &fast, &flex, nil)
	overridden := svc.ComputeTokenBreakdown(pricing, tokens, 1.0, nil, "priority", false)
	require.InDelta(t, (1000*1e-6+1000*2e-6)*1.5, overridden.TotalCost, 1e-12)
	require.NotEqual(t, base.TotalCost, overridden.TotalCost)

	flexCost := svc.ComputeTokenBreakdown(pricing, tokens, 1.0, nil, "flex", false)
	require.InDelta(t, (1000*1e-6+1000*2e-6)*0.8, flexCost.TotalCost, 1e-12)

	standard := svc.ComputeTokenBreakdown(pricing, tokens, 1.0, nil, "", false)
	require.InDelta(t, 1000*1e-6+1000*2e-6, standard.TotalCost, 1e-12)

	_, ok := appbilling.ChannelServiceTierMultiplierOverride("ultrafast", pricing)
	require.False(t, ok, "nil ultrafast override keeps model default")
}

func TestOpenAICacheCreationTTLCost(t *testing.T) {
	long := 4e-6
	pricing := &domain.ModelPricing{CacheCreationPricePerToken: 2e-6, CacheCreation12hPricePerToken: &long}
	cost, ok := appbilling.OpenAICacheCreationTTLCost(pricing, domain.UsageTokens{CacheCreationTokens: 300, CacheCreation30mTokens: 100, CacheCreation12hTokens: 200}, 2e-6)
	require.True(t, ok)
	require.InDelta(t, 100*2e-6+200*4e-6, cost, 1e-15)

	_, ok = appbilling.OpenAICacheCreationTTLCost(pricing, domain.UsageTokens{CacheCreationTokens: 300, CacheCreation30mTokens: 100, CacheCreation12hTokens: 100}, 2e-6)
	require.False(t, ok, "inconsistent split keeps aggregate billing")

	_, ok = appbilling.OpenAICacheCreationTTLCost(pricing, domain.UsageTokens{CacheCreationTokens: 300}, 2e-6)
	require.False(t, ok, "old usage without buckets keeps aggregate billing")

	flat := 3e-6
	appbilling.ApplyChannelCacheWriteTTLPrices(pricing, &flat, nil, nil)
	require.Nil(t, pricing.CacheCreation12hPricePerToken, "flat channel price applies to 12h writes")
}

func TestOpenAICacheCreationTTLTokensFromUsage(t *testing.T) {
	usage := gjson.Parse(`{"input_tokens_details":{"cache_write_tokens_details":{"ttl_30m_tokens":40,"ttl_12h_tokens":60}}}`)
	a, b := gatewayprotocol.OpenAICacheCreationTTLTokensFromUsage(usage, 100)
	require.Equal(t, 40, a)
	require.Equal(t, 60, b)

	a, b = gatewayprotocol.OpenAICacheCreationTTLTokensFromUsage(usage, 90)
	require.Zero(t, a+b)

	a, b = gatewayprotocol.OpenAICacheCreationTTLTokensFromUsage(gjson.Parse(`{"prompt_tokens_details":{}}`), 90)
	require.Zero(t, a+b)
}

func TestOpenAIGroupForcedServiceTier(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformOpenAI}
	group := &domain.Group{ID: 1, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, Hydrated: true}
	ctx := context.WithValue(context.Background(), ctxkey.Group, group)

	require.Empty(t, gatewaycore.OpenAIGroupForcedServiceTier(ctx, account, "gpt-5.1"))

	group.ForceOpenAIFast = true
	require.Equal(t, appsettings.OpenAIFastTierPriority, gatewaycore.OpenAIGroupForcedServiceTier(ctx, account, "gpt-5.1"))

	group.ForceOpenAIUltrafast = true
	require.Equal(t, appsettings.OpenAIFastTierPriority, gatewaycore.OpenAIGroupForcedServiceTier(ctx, account, "gpt-5.1"), "unsupported model falls back to Fast")

	require.Equal(t, appsettings.OpenAIFastTierUltrafast, gatewaycore.OpenAIGroupForcedServiceTier(ctx, account, "gpt-6-astra"))

	group.ForceOpenAIFast = false
	require.Empty(t, gatewaycore.OpenAIGroupForcedServiceTier(ctx, account, "gpt-5.1"))

	require.Empty(t, gatewaycore.OpenAIGroupForcedServiceTier(ctx, &domain.Account{Platform: domain.PlatformAnthropic}, "gpt-5.1"))

	sanitized := &domain.Group{Platform: domain.PlatformAnthropic, ForceOpenAIFast: true, FreeOpenAIFast: true}
	gatewaycore.SanitizeGroupOpenAIFast(sanitized)
	require.False(t, sanitized.ForceOpenAIFast || sanitized.FreeOpenAIFast)
}

func TestIntervalPricingKeepsChannelTierMultipliers(t *testing.T) {
	fast := 1.25
	in := 1e-6
	pricing := appbilling.IntervalToModelPricing(&domain.PricingInterval{InputPrice: &in}, false, &domain.ChannelModelPricing{FastMultiplier: &fast}, nil)
	require.NotNil(t, pricing.FastMultiplierOverride)
	require.Equal(t, fast, *pricing.FastMultiplierOverride)
}

func TestResponsesUsageKeepsCacheWriteTTLSplit(t *testing.T) {
	var usage apicompat.ResponsesUsage
	require.NoError(t, json.Unmarshal([]byte(`{"input_tokens":100,"output_tokens":1,"input_tokens_details":{"cache_write_tokens":40,"cache_write_tokens_details":{"ttl_30m_tokens":10,"ttl_12h_tokens":30}}}`), &usage))
	got := gatewaycore.CopyOpenAIUsageFromResponsesUsage(&usage)
	require.Equal(t, 40, got.CacheCreationInputTokens)
	require.Equal(t, 10, got.CacheCreation30mInputTokens)
	require.Equal(t, 30, got.CacheCreation12hInputTokens)

	var bad apicompat.ResponsesUsage
	require.NoError(t, json.Unmarshal([]byte(`{"input_tokens":100,"input_tokens_details":{"cache_write_tokens":40,"cache_write_tokens_details":{"ttl_30m_tokens":10,"ttl_12h_tokens":20}}}`), &bad))
	require.Zero(t, bad.CacheCreation30mInputTokens)
	require.Zero(t, bad.CacheCreation12hInputTokens)
}

func TestOpenAIUsagePricingAtContext(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	require.Equal(t, at, gatewaycore.OpenAIUsagePricingAtFromContext(gatewaycore.WithOpenAIUsagePricingAt(context.Background(), at)))
	require.True(t, gatewaycore.OpenAIUsagePricingAtFromContext(context.Background()).IsZero())
}
