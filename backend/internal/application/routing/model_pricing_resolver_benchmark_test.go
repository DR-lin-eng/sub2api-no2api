//go:build unit

package routing

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

func BenchmarkModelPricingResolverNoChannelPricing(b *testing.B) {
	const groupID = int64(100)

	channelService := &ChannelService{}
	channelService.cache.Store(populateChannelCache(
		[]domain.Channel{{
			ID:       1,
			Status:   domain.StatusActive,
			GroupIDs: []int64{groupID},
		}},
		map[int64]string{groupID: domain.PlatformAnthropic},
	))
	resolver := appbilling.NewModelPricingResolver(channelService, newTestBillingServiceForResolver())
	ctx := context.Background()
	gid := groupID
	input := domain.PricingInput{Model: "claude-sonnet-4", GroupID: &gid}

	b.Run("single_cache_lookup", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			testutil.ModelPricingResolverBenchmarkSink = resolver.Resolve(ctx, input)
		}
	})

	b.Run("legacy_duplicate_cache_lookup", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			testutil.ModelPricingResolverBenchmarkSink = resolver.Resolve(ctx, input)
			testutil.ModelPricingResolverChannelBenchmarkSink = channelService.GetChannelModelPricing(ctx, groupID, input.Model)
		}
	})
}
