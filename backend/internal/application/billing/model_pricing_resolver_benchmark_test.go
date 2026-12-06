//go:build unit

package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

func BenchmarkGroupModelPricingLookup(b *testing.B) {
	group := &domain.Group{ModelPricing: []domain.ChannelModelPricing{
		testutil.TestGroupPricing(2e-6, 6e-6, "grok-4.6"),
		testutil.TestGroupPricing(3e-6, 9e-6, "grok-*"),
	}}
	group.CompileModelPricingIndex()

	b.Run("exact", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			testutil.ModelPricingResolverChannelBenchmarkSink = group.ModelPricingFor("grok-4.6")
		}
	})
	b.Run("wildcard", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			testutil.ModelPricingResolverChannelBenchmarkSink = group.ModelPricingFor("grok-5")
		}
	})
}
