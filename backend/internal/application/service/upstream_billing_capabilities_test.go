//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChannelServiceTierMultiplierOverride(t *testing.T) {
	svc := newTestBillingService()
	fast, flex := 1.5, 0.8
	pricing := &ModelPricing{
		InputPricePerToken:         1e-6,
		InputPricePerTokenPriority: 4e-6,
		OutputPricePerToken:        2e-6,
	}
	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 1000}

	base := svc.computeTokenBreakdown(pricing, tokens, 1.0, nil, "priority", false)
	applyChannelServiceTierMultipliers(pricing, &fast, &flex, nil)
	overridden := svc.computeTokenBreakdown(pricing, tokens, 1.0, nil, "priority", false)
	require.InDelta(t, (1000*1e-6+1000*2e-6)*1.5, overridden.TotalCost, 1e-12)
	require.NotEqual(t, base.TotalCost, overridden.TotalCost)

	flexCost := svc.computeTokenBreakdown(pricing, tokens, 1.0, nil, "flex", false)
	require.InDelta(t, (1000*1e-6+1000*2e-6)*0.8, flexCost.TotalCost, 1e-12)

	standard := svc.computeTokenBreakdown(pricing, tokens, 1.0, nil, "", false)
	require.InDelta(t, 1000*1e-6+1000*2e-6, standard.TotalCost, 1e-12)

	_, ok := channelServiceTierMultiplierOverride("ultrafast", pricing)
	require.False(t, ok, "nil ultrafast override keeps model default")
}

func TestOpenAICacheCreationTTLCost(t *testing.T) {
	long := 4e-6
	pricing := &ModelPricing{CacheCreationPricePerToken: 2e-6, CacheCreation12hPricePerToken: &long}
	cost, ok := openAICacheCreationTTLCost(pricing, UsageTokens{CacheCreationTokens: 300, CacheCreation30mTokens: 100, CacheCreation12hTokens: 200}, 2e-6)
	require.True(t, ok)
	require.InDelta(t, 100*2e-6+200*4e-6, cost, 1e-15)

	_, ok = openAICacheCreationTTLCost(pricing, UsageTokens{CacheCreationTokens: 300, CacheCreation30mTokens: 100, CacheCreation12hTokens: 100}, 2e-6)
	require.False(t, ok, "inconsistent split keeps aggregate billing")

	_, ok = openAICacheCreationTTLCost(pricing, UsageTokens{CacheCreationTokens: 300}, 2e-6)
	require.False(t, ok, "old usage without buckets keeps aggregate billing")

	flat := 3e-6
	applyChannelCacheWriteTTLPrices(pricing, &flat, nil, nil)
	require.Nil(t, pricing.CacheCreation12hPricePerToken, "flat channel price applies to 12h writes")
}

func TestOpenAICacheCreationTTLTokensFromUsage(t *testing.T) {
	usage := gjson.Parse(`{"input_tokens_details":{"cache_write_tokens_details":{"ttl_30m_tokens":40,"ttl_12h_tokens":60}}}`)
	a, b := openAICacheCreationTTLTokensFromUsage(usage, 100)
	require.Equal(t, 40, a)
	require.Equal(t, 60, b)

	a, b = openAICacheCreationTTLTokensFromUsage(usage, 90)
	require.Zero(t, a+b)

	a, b = openAICacheCreationTTLTokensFromUsage(gjson.Parse(`{"prompt_tokens_details":{}}`), 90)
	require.Zero(t, a+b)
}

func TestOpenAIGroupForcedServiceTier(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI}
	group := &Group{ID: 1, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true}
	ctx := context.WithValue(context.Background(), ctxkey.Group, group)

	require.Empty(t, openAIGroupForcedServiceTier(ctx, account, "gpt-5.1"))

	group.ForceOpenAIFast = true
	require.Equal(t, OpenAIFastTierPriority, openAIGroupForcedServiceTier(ctx, account, "gpt-5.1"))

	group.ForceOpenAIUltrafast = true
	require.Equal(t, OpenAIFastTierPriority, openAIGroupForcedServiceTier(ctx, account, "gpt-5.1"), "unsupported model falls back to Fast")

	require.Equal(t, OpenAIFastTierUltrafast, openAIGroupForcedServiceTier(ctx, account, "gpt-6-astra"))

	group.ForceOpenAIFast = false
	require.Empty(t, openAIGroupForcedServiceTier(ctx, account, "gpt-5.1"))

	require.Empty(t, openAIGroupForcedServiceTier(ctx, &Account{Platform: PlatformAnthropic}, "gpt-5.1"))

	sanitized := &Group{Platform: PlatformAnthropic, ForceOpenAIFast: true, FreeOpenAIFast: true}
	sanitizeGroupOpenAIFast(sanitized)
	require.False(t, sanitized.ForceOpenAIFast || sanitized.FreeOpenAIFast)
}
