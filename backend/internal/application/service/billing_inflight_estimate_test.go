//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func newInflightEstimateTestDeps(cfg config.InflightReservationConfig) inflightEstimateDeps {
	c := &config.Config{Billing: config.BillingConfig{InflightReservation: cfg}}
	billing := NewBillingService(c, nil)
	return inflightEstimateDeps{cfg: c, billing: billing, resolver: NewModelPricingResolver(nil, billing)}
}

func inflightEstimateTestKey(rate float64) *APIKey {
	gid := int64(7)
	return &APIKey{User: &User{ID: 1}, GroupID: &gid, Group: &Group{ID: gid, RateMultiplier: rate}}
}

func TestInflightEstimateTokenUsesModelPriceAndLimits(t *testing.T) {
	d := newInflightEstimateTestDeps(config.InflightReservationConfig{DefaultMaxTokens: 1000, MaxOutputTokens: 2000, MaxInputTokens: 500})
	const model = "claude-sonnet-4-5"
	pricing, err := d.billing.GetModelPricing(model)
	require.NoError(t, err)

	got, ok := d.estimate(context.Background(), inflightEstimateTestKey(2), InflightEstimateRequest{Model: model, BodyBytes: 400})
	require.True(t, ok)
	require.InDelta(t, (100*pricing.InputPricePerToken+1000*pricing.OutputPricePerToken)*2, got, 1e-12)

	got, ok = d.estimate(context.Background(), inflightEstimateTestKey(1), InflightEstimateRequest{Model: model, BodyBytes: 1 << 20, MaxTokens: 1 << 20})
	require.True(t, ok)
	require.InDelta(t, 500*pricing.InputPricePerToken+2000*pricing.OutputPricePerToken, got, 1e-12)
}

func TestInflightEstimateSkipsFreeAndUnmeteredAndReportsUnpriced(t *testing.T) {
	d := newInflightEstimateTestDeps(config.InflightReservationConfig{})
	got, ok := d.estimate(context.Background(), inflightEstimateTestKey(0), InflightEstimateRequest{Model: "claude-sonnet-4-5"})
	require.True(t, ok)
	require.Zero(t, got)

	got, ok = d.estimate(context.Background(), inflightEstimateTestKey(1), InflightEstimateRequest{})
	require.True(t, ok)
	require.Zero(t, got)

	got, ok = d.estimate(context.Background(), inflightEstimateTestKey(1), InflightEstimateRequest{Model: "no-such-model-xyz"})
	require.False(t, ok)
	require.Zero(t, got)

	_, ok = d.estimate(context.Background(), nil, InflightEstimateRequest{Model: "claude-sonnet-4-5"})
	require.False(t, ok)
}

func TestInflightEstimateBillingModelCandidates(t *testing.T) {
	d := newInflightEstimateTestDeps(config.InflightReservationConfig{DefaultMaxTokens: 1000})
	key := inflightEstimateTestKey(1)
	want, ok := d.estimate(context.Background(), key, InflightEstimateRequest{Model: "claude-sonnet-4-5"})
	require.True(t, ok)

	d.resolveMapping = func(context.Context, int64, string) ChannelMappingResult {
		return ChannelMappingResult{MappedModel: "claude-sonnet-4-5", BillingModelSource: BillingModelSourceChannelMapped}
	}
	got, ok := d.estimate(context.Background(), key, InflightEstimateRequest{Model: "alias-without-price"})
	require.True(t, ok)
	require.InDelta(t, want, got, 1e-12)

	d.resolveMapping = func(context.Context, int64, string) ChannelMappingResult {
		return ChannelMappingResult{MappedModel: "claude-sonnet-4-5", BillingModelSource: BillingModelSourceRequested}
	}
	got, ok = d.estimate(context.Background(), key, InflightEstimateRequest{Model: "alias-without-price"})
	require.True(t, ok, "requested source falls back to the forwarded model when the alias has no price")
	require.InDelta(t, want, got, 1e-12)
}

func TestInflightEstimateImageVideoAndSearch(t *testing.T) {
	d := newInflightEstimateTestDeps(config.InflightReservationConfig{})
	key := inflightEstimateTestKey(1)
	p1, p4 := 0.02, 0.5
	key.Group.ImagePrice1K, key.Group.ImagePrice4K = &p1, &p4
	got, ok := d.estimate(context.Background(), key, InflightEstimateRequest{Model: "gpt-image-1", Kind: InflightEstimateImage, Units: 3})
	require.True(t, ok)
	require.InDelta(t, 1.5, got, 1e-9, "image estimate uses the most expensive size tier")

	v := 0.1
	key.Group.VideoPrice720P = &v
	got, ok = d.estimate(context.Background(), key, InflightEstimateRequest{Model: "some-video-model", Kind: InflightEstimateVideo, VideoResolution: "720p", VideoDurationSeconds: 10})
	require.True(t, ok)
	require.InDelta(t, 1.0, got, 1e-9)

	search := 0.25
	key.Group.WebSearchPricePerCall = &search
	got, ok = d.estimate(context.Background(), key, InflightEstimateRequest{Model: "no-such-model-xyz", Kind: InflightEstimatePerRequest, SearchCalls: 2})
	require.True(t, ok)
	require.InDelta(t, 0.5, got, 1e-9)
}

func TestReserveInflightAmountAppliesCap(t *testing.T) {
	cache := &inflightReservationCacheStub{balance: 100, entries: map[string]float64{}}
	svc := newInflightReservationTestService(cache, config.InflightReservationConfig{Enabled: true, Mode: config.InflightReservationModeModel, MaxReservationUSD: 2})
	release, err := svc.ReserveInflightAmount(context.Background(), &User{ID: 1}, nil, nil, 50)
	require.NoError(t, err)
	require.Len(t, cache.entries, 1)
	for _, v := range cache.entries {
		require.InDelta(t, 2.0, v, 1e-12)
	}
	release()
	require.Empty(t, cache.entries)

	_, err = svc.ReserveInflightAmount(context.Background(), &User{ID: 1}, nil, nil, 0)
	require.NoError(t, err)
	require.Empty(t, cache.entries, "zero estimate does not reserve")
}
