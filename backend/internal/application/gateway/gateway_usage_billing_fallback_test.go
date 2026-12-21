//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestSelectBillableModelPricingCompositeAliasUsesConcreteModel(t *testing.T) {
	svc := &GatewayService{billingService: nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(&config.Config{}, nil))}
	apiKey := &domain.APIKey{Group: &domain.Group{Platform: domain.PlatformComposite}}
	ctx := context.Background()

	model, resolved := svc.selectBillableModelPricing(ctx, apiKey, "all/claude", "claude-opus-4-7")
	require.Equal(t, "claude-opus-4-7", model)
	require.True(t, billingPricingResolvable(resolved))

	model, resolved = svc.selectBillableModelPricing(ctx, apiKey, "team/best", "claude-sonnet-4")
	require.Equal(t, "claude-sonnet-4", model)
	require.True(t, billingPricingResolvable(resolved))
}

func TestSelectBillableModelPricingGeneralFallback(t *testing.T) {
	svc := &GatewayService{billingService: nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(&config.Config{}, nil))}
	apiKey := &domain.APIKey{}
	ctx := context.Background()

	model, resolved := svc.selectBillableModelPricing(ctx, apiKey, "team/best", "", "claude-sonnet-4")
	require.Equal(t, "claude-sonnet-4", model)
	require.True(t, billingPricingResolvable(resolved))

	model, resolved = svc.selectBillableModelPricing(ctx, apiKey, "claude-sonnet-4", "", "claude-opus-4")
	require.Equal(t, "claude-sonnet-4", model)
	require.True(t, billingPricingResolvable(resolved))

	model, resolved = svc.selectBillableModelPricing(ctx, apiKey, "team/best", "", "another/alias", "")
	require.Equal(t, "team/best", model)
	require.False(t, billingPricingResolvable(resolved))

	model, resolved = svc.selectBillableModelPricing(ctx, apiKey, "", "", "claude-sonnet-4")
	require.Equal(t, "claude-sonnet-4", model)
	require.True(t, billingPricingResolvable(resolved))
}

func TestSelectBillableModelPricingKeepsExplicitCompositeChannelAlias(t *testing.T) {
	groupID := int64(10)
	price := 0.007
	cache := testutil.NewChannelFixture()
	cache.PricingByGroupModel[testutil.ChannelModelKey{GroupID: groupID, Platform: domain.PlatformAnthropic, Model: "team/best"}] = &domain.ChannelModelPricing{
		BillingMode:     domain.BillingModePerRequest,
		PerRequestPrice: &price,
	}
	cache.ChannelByGroupID[groupID] = &domain.Channel{ID: 1, Status: domain.StatusActive}
	cache.GroupPlatform[groupID] = domain.PlatformComposite
	cache.LoadedAt = time.Now()
	var channelService *routing.ChannelService
	channelService = newTestChannelServiceFromFixture(cache)
	billingService := appbilling.NewBillingService(&config.Config{}, nil)
	svc := &GatewayService{
		billingService: nilcontract.Normalize[GatewayBillingEngine](billingService),
		channelService: nilcontract.Normalize[GatewayChannelReader](channelService),
		resolver:       nilcontract.Normalize[GatewayModelPricingResolver](appbilling.NewModelPricingResolver(channelService, billingService)),
	}
	ctx := routing.WithResolvedTargetPlatform(context.Background(), domain.PlatformAnthropic)
	apiKey := &domain.APIKey{Group: &domain.Group{ID: groupID, Platform: domain.PlatformComposite}}

	model, resolved := svc.selectBillableModelPricing(ctx, apiKey, "team/best", "claude-opus-4-7")
	require.Equal(t, "team/best", model)
	require.NotNil(t, resolved)
	require.Equal(t, appbilling.PricingSourceChannel, resolved.Source)
}

func TestSystemOnePriceExplicitChannelAndGroup(t *testing.T) {
	price := 0.19
	cache := testutil.NewChannelFixture()
	cache.PricingByGroupModel[testutil.ChannelModelKey{GroupID: 33, Platform: domain.PlatformTypeSafe, Model: "alias"}] = &domain.ChannelModelPricing{BillingMode: domain.BillingModePerRequest, PerRequestPrice: &price}
	cache.ChannelByGroupID[33] = &domain.Channel{ID: 1, Status: domain.StatusActive}
	cache.GroupPlatform[33] = domain.PlatformComposite
	cache.LoadedAt = time.Now()
	channel := newTestChannelServiceFromFixture(cache)
	billing := appbilling.NewBillingService(&config.Config{}, nil)
	svc := &GatewayService{billingService: billing, resolver: appbilling.NewModelPricingResolver(channel, billing)}
	req := SystemOneRequest{Model: "jev-latest", APIKey: &domain.APIKey{Group: &domain.Group{ID: 33, Platform: domain.PlatformComposite}}, UsageFields: appbilling.ChannelUsageFields{BillingModelSource: domain.BillingModelSourceRequested, OriginalModel: "alias"}}
	acc := &domain.Account{Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey}
	ctx := routing.WithResolvedTargetPlatform(t.Context(), domain.PlatformTypeSafe)
	selected, err := svc.systemOnePrice(ctx, req, acc, "jev-1.16.0")
	require.NoError(t, err)
	require.Equal(t, "alias", selected.model)
	require.Equal(t, appbilling.PricingSourceChannel, selected.resolved.Source)
	req.APIKey.Group.ModelPricing = []domain.ChannelModelPricing{{Models: []string{"alias"}, InputPrice: &price}}
	req.APIKey.Group.CompileModelPricingIndex()
	selected, err = svc.systemOnePrice(ctx, req, acc, "jev-1.16.0")
	require.NoError(t, err)
	require.Equal(t, appbilling.PricingSourceGroup, selected.resolved.Source)
}
