package gateway

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

var imageCountBillingBenchmarkCost *appbilling.CostBreakdown

func BenchmarkImageCountBillingPricing(b *testing.B) {
	for _, tc := range []struct {
		name               string
		enabled, dedicated bool
	}{{"legacy", false, true}, {"mixed", true, false}, {"dedicated", true, true}} {
		b.Run(tc.name, func(b *testing.B) {
			gid := int64(905)
			model := "gpt-image-1"
			input, output, perImage := 3e-6, 15e-6, .3
			cache := testutil.NewChannelFixture()
			cache.PricingByGroupModel[testutil.ChannelModelKey{GroupID: gid, Model: model}] = &domain.ChannelModelPricing{BillingMode: domain.BillingModeToken, InputPrice: &input, OutputPrice: &output}
			cache.ChannelByGroupID[gid] = &domain.Channel{ID: gid, Status: domain.StatusActive}
			cache.GroupPlatform[gid] = ""
			cache.LoadedAt = time.Now()
			cs := newTestChannelServiceFromFixture(cache)
			billing := appbilling.NewBillingService(&config.Config{}, nil)
			resolver := appbilling.NewModelPricingResolver(cs, billing)
			group := &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, Hydrated: true, AllowImageGeneration: true, ImagePrice1K: &perImage}
			raw, _ := json.Marshal(map[string]bool{"ImageCountBilling": tc.enabled})
			if err := json.Unmarshal(raw, group); err != nil {
				b.Fatal(err)
			}
			result := &domain.ForwardResult{Model: model, ImageCount: 2, ImageSize: "1K", Usage: domain.ClaudeUsage{InputTokens: 1000, OutputTokens: 100}}
			raw, _ = json.Marshal(map[string]bool{"ImageEndpoint": tc.dedicated})
			if err := json.Unmarshal(raw, result); err != nil {
				b.Fatal(err)
			}
			key := &domain.APIKey{ID: 5, GroupID: &gid, Group: group}
			svc := &GatewayService{billingService: nilcontract.Normalize[GatewayBillingEngine](billing), resolver: nilcontract.Normalize[GatewayModelPricingResolver](resolver)}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				imageCountBillingBenchmarkCost = svc.calculateRecordUsageCost(context.Background(), result, key, model, 1, 1, nil)
			}
		})
	}
}
