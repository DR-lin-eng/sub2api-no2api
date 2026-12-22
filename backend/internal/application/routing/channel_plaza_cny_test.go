//go:build unit

package routing

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestSeedancePlazaFollowsCurrencyAndKeepsOverrides(t *testing.T) {
	const model = "doubao-seedance-2-6-261215"
	enabled := true
	billing := appbilling.NewBillingService(&config.Config{}, nil)
	billing.SetCNYPricingSource(func() bool { return enabled })
	svc := newPlazaChannelService(nil, nil, nil)
	svc.cnyDisplayPricing = billing.CNYOfficialPricing
	svc.seedancePricing = billing.SeedanceVideoPricing
	explicit := 0.000017
	for _, tc := range []struct {
		cny      bool
		currency string
		rate     float64
	}{{true, "CNY", 70e-6}, {false, "USD", 11.7e-6}} {
		enabled = tc.cny
		models := []domain.SupportedModel{
			{Name: model, Platform: domain.PlatformMultimodal},
			{Name: model, Platform: domain.PlatformMultimodal, Pricing: &domain.ChannelModelPricing{BillingMode: domain.BillingModeToken, OutputPrice: &explicit}},
		}
		svc.fillGlobalPricingFallback(models)
		require.Equal(t, tc.currency, models[0].Currency)
		require.InDelta(t, tc.rate, *models[0].Pricing.OutputPrice, 1e-12)
		official := svc.lookupOfficialPricing(model, map[string]*PlazaOfficialPricing{})
		require.Equal(t, tc.currency, official.Currency)
		require.InDelta(t, tc.rate, *official.OutputPrice, 1e-12)
		require.Empty(t, models[1].Currency)
		require.Equal(t, explicit, *models[1].Pricing.OutputPrice)
	}
}

func TestListPlazaGroups_ShowsCNYPricesForCatalogPricedChineseModels(t *testing.T) {
	enabled := true
	billing := appbilling.NewBillingService(&config.Config{}, nil)
	billing.SetCNYPricingSource(func() bool { return enabled })

	channels := []domain.Channel{
		{ID: 1, Name: "ds", Status: domain.StatusActive, GroupIDs: []int64{10}, ModelPricing: []domain.ChannelModelPricing{
			{Platform: domain.PlatformDeepseek, Models: []string{"deepseek-flash"}, BillingMode: domain.BillingModeToken},
		}},
		plazaPricedChannel(2, "priced", []int64{10}, domain.PlatformDeepseek, "deepseek-v4-pro"),
	}
	groups := []domain.Group{{ID: 10, Name: "g", Platform: domain.PlatformDeepseek, RateMultiplier: 1}}
	svc := newPlazaChannelService(channels, groups, nil)
	svc.cnyDisplayPricing = billing.CNYOfficialPricing

	models := func() map[string]PlazaModel {
		out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
		require.NoError(t, err)
		require.Len(t, out, 1)
		byName := map[string]PlazaModel{}
		for _, m := range out[0].Models {
			byName[m.Name] = m
		}
		return byName
	}

	got := models()
	flash := got["deepseek-flash"]
	require.Equal(t, PlazaCurrencyCNY, flash.Currency)
	require.InDelta(t, 1e-6, *flash.Pricing.InputPrice, 1e-12)
	require.InDelta(t, 4e-6, *flash.Pricing.OutputPrice, 1e-12)
	require.NotNil(t, flash.OfficialPricing)
	require.Equal(t, PlazaCurrencyCNY, flash.OfficialPricing.Currency)

	priced := got["deepseek-v4-pro"]
	require.Empty(t, priced.Currency, "explicit channel prices keep their own unit")
	require.InDelta(t, 3e-6, *priced.Pricing.InputPrice, 1e-12)
	require.Equal(t, PlazaCurrencyCNY, priced.OfficialPricing.Currency)

	enabled = false
	got = models()
	require.Empty(t, got["deepseek-flash"].Currency)
	require.Nil(t, got["deepseek-flash"].OfficialPricing, "no catalog in this test, so USD official price is absent")
}
