//go:build unit

package routing

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestPlazaGroupFixedPricingMatchesBillingPrecedence(t *testing.T) {
	for _, mode := range []domain.BillingMode{domain.BillingModeImage, domain.BillingModePerRequest, domain.BillingModeVideo} {
		for _, pattern := range []string{"fixture-image", "fixture-*"} {
			group := domain.Group{ID: 1, Name: "fixture", Platform: domain.PlatformOpenAI, ImagePrice1K: testutil.TestPtrFloat64(.9), ModelPricing: []domain.ChannelModelPricing{{Models: []string{pattern}, BillingMode: mode, PerRequestPrice: testutil.TestPtrFloat64(.12), Intervals: []domain.PricingInterval{{TierLabel: "1K", PerRequestPrice: testutil.TestPtrFloat64(.14)}}}}}
			channel := domain.Channel{ID: 1, Name: "fixture", Status: domain.StatusActive, GroupIDs: []int64{1}, ModelPricing: []domain.ChannelModelPricing{{Platform: domain.PlatformOpenAI, Models: []string{"fixture-image"}, BillingMode: domain.BillingModeImage, PerRequestPrice: testutil.TestPtrFloat64(.5)}}}
			plaza, err := newPlazaChannelService([]domain.Channel{channel}, []domain.Group{group}, nil).ListPlazaGroups(context.Background(), PlazaListOptions{})
			require.NoError(t, err)
			require.Len(t, plaza, 1)
			require.Len(t, plaza[0].Models, 1)
			card := plaza[0].Models[0].Pricing
			require.Equal(t, mode, card.BillingMode)
			require.InDelta(t, .12, *card.PerRequestPrice, 1e-12)
			require.Len(t, card.Intervals, 1)
			require.InDelta(t, .14, *card.Intervals[0].PerRequestPrice, 1e-12)
			require.InDelta(t, .5, *channel.ModelPricing[0].PerRequestPrice, 1e-12)
			group.CompileModelPricingIndex()
			resolved := appbilling.NewModelPricingResolver(nil, newTestBillingService()).Resolve(context.Background(), domain.PricingInput{Model: "fixture-image", Group: &group})
			require.Equal(t, mode, resolved.Mode)
			require.Equal(t, appbilling.PricingSourceGroup, resolved.Source)
		}
	}
}
