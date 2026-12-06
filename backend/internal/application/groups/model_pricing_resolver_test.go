//go:build unit

package groups

import (
	"context"
	"testing"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
)

// helper: creates a resolver wired to a ChannelService that returns the given
// channel (active, groupID=100, platform=anthropic) with the specified pricing.
func newResolverWithChannel(t *testing.T, pricing []domain.ChannelModelPricing) *appbilling.ModelPricingResolver {
	t.Helper()
	const groupID = 100
	repo := &mockChannelRepository{
		listAllFn: func(_ context.Context) ([]domain.Channel, error) {
			return []domain.Channel{{
				ID:           1,
				Name:         "test-channel",
				Status:       domain.StatusActive,
				GroupIDs:     []int64{groupID},
				ModelPricing: pricing,
			}}, nil
		},
		getGroupPlatformsFn: func(_ context.Context, _ []int64) (map[int64]string, error) {
			return map[int64]string{groupID: "anthropic"}, nil
		},
	}
	cs := approuting.NewChannelService(repo, nil, nil, nil)
	bs := newTestBillingServiceForResolver()
	return appbilling.NewModelPricingResolver(cs, bs)
}

func newTestBillingServiceForResolver() *appbilling.BillingService {
	return appbilling.NewBillingServiceWithFallbackPrices(nil, map[string]*domain.ModelPricing{
		"claude-sonnet-4": {
			InputPricePerToken: 3e-6, OutputPricePerToken: 15e-6,
			CacheCreationPricePerToken: 3.75e-6, CacheReadPricePerToken: 0.3e-6,
			SupportsCacheBreakdown: false,
		},
	})
}

// groupIDPtr returns a pointer to groupID 100 (the test constant).
func groupIDPtr() *int64 { v := int64(100); return &v }
