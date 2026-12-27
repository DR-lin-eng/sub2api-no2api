package gateway

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestImageCountBillingChannelContextTier(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		gid := int64(906)
		model := "gpt-image-1"
		cache := testutil.NewChannelFixture()
		limit, cheap, expensive := 1000, .1, .3
		cache.PricingByGroupModel[testutil.ChannelModelKey{GroupID: gid, Model: model}] = &domain.ChannelModelPricing{
			BillingMode: domain.BillingModePerRequest,
			Intervals:   []domain.PricingInterval{{MinTokens: 0, MaxTokens: &limit, PerRequestPrice: &cheap}, {MinTokens: 1000, PerRequestPrice: &expensive}},
		}
		cache.ChannelByGroupID[gid] = &domain.Channel{ID: gid, Status: domain.StatusActive}
		resolver := appbilling.NewModelPricingResolver(newTestChannelServiceFromFixture(cache), appbilling.NewBillingService(&config.Config{}, nil))
		key := &domain.APIKey{ID: 6, GroupID: &gid, Group: &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, Hydrated: true, AllowImageGeneration: true, ImageCountBilling: enabled}}
		generic := &GatewayService{billingService: nilcontract.Normalize[GatewayBillingEngine](resolver.BillingEngine()), resolver: nilcontract.Normalize[GatewayModelPricingResolver](resolver)}
		cost := generic.calculateRecordUsageCost(context.Background(), &domain.ForwardResult{
			Model: model, ImageCount: 2, ImageEndpoint: true, ImageSize: "1K", Usage: domain.ClaudeUsage{InputTokens: 5000, OutputTokens: 100},
		}, key, model, 1, 1, nil)
		require.InDelta(t, .6, cost.TotalCost, 1e-12)
		openai := &OpenAIGatewayService{billingService: nilcontract.Normalize[GatewayBillingEngine](resolver.BillingEngine()), resolver: nilcontract.Normalize[GatewayModelPricingResolver](resolver)}
		resolved, err := openai.CalculateOpenAIRecordUsageCostWithResolution(context.Background(), &domain.OpenAIForwardResult{
			Model: model, ImageCount: 2, ImageEndpoint: true, ImageSize: "1K", Usage: domain.OpenAIUsage{InputTokens: 5000, OutputTokens: 100},
		}, key, []string{model}, 1, 1, 1, 1, domain.UsageTokens{InputTokens: 5000, OutputTokens: 100}, "", false, false)
		require.NoError(t, err)
		require.InDelta(t, .6, resolved.Cost.TotalCost, 1e-12)
	}
}

func TestImageCountBillingFallsBackFromTokenPricing(t *testing.T) {
	gid := int64(907)
	model := "gpt-image-1"
	resolver := newOpenAITokenImageChannelPricingResolverForTest(t, gid, model)
	key := &domain.APIKey{ID: 7, GroupID: &gid, Group: &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, Hydrated: true, AllowImageGeneration: true, ImageCountBilling: true}}
	svc := &GatewayService{billingService: nilcontract.Normalize[GatewayBillingEngine](resolver.BillingEngine()), resolver: nilcontract.Normalize[GatewayModelPricingResolver](resolver)}
	cost := svc.calculateRecordUsageCost(context.Background(), &domain.ForwardResult{Model: model, ImageCount: 2, ImageEndpoint: true, ImageSize: "1K"}, key, model, 1, 1, nil)
	want := resolver.BillingEngine().CalculateImageCost(model, "1K", 2, nil, 1)
	require.Positive(t, want.TotalCost)
	require.InDelta(t, want.TotalCost, cost.TotalCost, 1e-12)
}

func TestImageBillingSeparatesUnmeasuredAndZero(t *testing.T) {
	gid := int64(712)
	model := "gpt-image-1"
	rate := 0.17
	cache := testutil.NewChannelFixture()
	cache.ChannelByGroupID[gid] = &domain.Channel{ID: gid, Status: domain.StatusActive}
	cache.PricingByGroupModel[testutil.ChannelModelKey{GroupID: gid, Model: model}] = &domain.ChannelModelPricing{BillingMode: domain.BillingModeImage, PerRequestPrice: &rate}
	resolver := appbilling.NewModelPricingResolver(newTestChannelServiceFromFixture(cache), appbilling.NewBillingService(&config.Config{}, nil))
	key := &domain.APIKey{ID: 6, GroupID: &gid, Group: &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, Hydrated: true, AllowImageGeneration: true}}
	svc := &OpenAIGatewayService{billingService: nilcontract.Normalize[GatewayBillingEngine](resolver.BillingEngine()), resolver: nilcontract.Normalize[GatewayModelPricingResolver](resolver)}
	for _, tc := range []struct {
		unmeasured bool
		tokens     int
		want       float64
	}{{false, 0, 0}, {true, 0, rate}, {false, 17, rate}} {
		result := &domain.OpenAIForwardResult{Model: model, ImageCountUnmeasured: tc.unmeasured, Usage: domain.OpenAIUsage{InputTokens: 20, ImageOutputTokens: tc.tokens}}
		cost, err := svc.CalculateOpenAIRecordUsageCostWithResolution(t.Context(), result, key, []string{model}, 1, 1, 1, 1, domain.UsageTokens{InputTokens: 20, ImageOutputTokens: tc.tokens}, "", false, false)
		require.NoError(t, err)
		require.InDelta(t, tc.want, cost.Cost.TotalCost, 1e-12)
	}
}
