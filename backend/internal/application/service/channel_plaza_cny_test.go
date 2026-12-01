//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestListPlazaGroups_ShowsCNYPricesForCatalogPricedChineseModels(t *testing.T) {
	enabled := true
	billing := NewBillingService(&config.Config{}, nil)
	billing.SetCNYPricingSource(func() bool { return enabled })

	channels := []Channel{
		{ID: 1, Name: "ds", Status: StatusActive, GroupIDs: []int64{10}, ModelPricing: []ChannelModelPricing{
			{Platform: PlatformDeepseek, Models: []string{"deepseek-flash"}, BillingMode: BillingModeToken},
		}},
		plazaPricedChannel(2, "priced", []int64{10}, PlatformDeepseek, "deepseek-v4-pro"),
	}
	groups := []Group{{ID: 10, Name: "g", Platform: PlatformDeepseek, RateMultiplier: 1}}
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
