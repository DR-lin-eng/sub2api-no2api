//go:build unit

package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestSeedanceOfficialPriceMatrix(t *testing.T) {
	enabled := true
	svc := NewBillingService(&config.Config{}, nil)
	svc.SetCNYPricingSource(func() bool { return enabled })
	for _, tc := range []struct {
		version, tier                        string
		rmb, rmbWithVideo, usd, usdWithVideo float64
	}{
		{"2-6-261215", "720p", 70, 42, 11.7, 7},
		{"2-6-261215", "1080p", 77, 46, 12.8, 7.7},
		{"2-6-261215", "4k", 31, 19, 5.2, 3.2},
		{"2-5-260628", "480p", 70, 42, 10.7, 6.4},
		{"2-5-260628", "720p", 70, 42, 10.7, 6.4},
		{"2-5-260628", "1080p", 77, 46, 11.7, 7},
		{"2-5-260628", "4k", 31, 19, 4.7, 2.9},
		{"2-5-flash-261115", "480p", 46, 28, 7, 4.3},
		{"2-5-flash-261115", "720p", 46, 28, 7, 4.3},
		{"2-0-260128", "480p", 46, 28, 7, 4.3},
		{"2-0-260128", "720p", 46, 28, 7, 4.3},
		{"2-0-260128", "1080p", 51, 31, 7.7, 4.7},
		{"2-0-260128", "4k", 26, 16, 4, 2.4},
		{"2-0-fast-260128", "480p", 37, 22, 5.6, 3.3},
		{"2-0-fast-260128", "720p", 37, 22, 5.6, 3.3},
		{"2-0-mini-260615", "480p", 23, 14, 3.5, 2.1},
		{"2-0-mini-260615", "720p", 23, 14, 3.5, 2.1},
	} {
		for _, prefix := range []string{"doubao-seedance-", "dreamina-seedance-"} {
			model := prefix + tc.version
			require.Contains(t, mediaprotocol.SeedanceResolutions(model), tc.tier)
			for _, mode := range []struct {
				cny, withVideo bool
				currency       string
				perMillion     float64
			}{{true, false, "CNY", tc.rmb}, {true, true, "CNY", tc.rmbWithVideo}, {false, false, "USD", tc.usd}, {false, true, "USD", tc.usdWithVideo}} {
				enabled = mode.cny
				price, currency := svc.SeedanceVideoPricing(model, tc.tier, mode.withVideo)
				require.NotNil(t, price, model)
				require.Equal(t, mode.currency, currency, model)
				require.InDelta(t, mode.perMillion, price.OutputPricePerToken*1e6, 1e-9, model)
				if tc.tier == "720p" && !mode.withVideo {
					reference, err := svc.GetModelPricing(model)
					require.NoError(t, err)
					require.Equal(t, price.OutputPricePerToken, reference.OutputPricePerToken)
					require.Equal(t, mode.cny, svc.CNYOfficialPricing(model) != nil)
				}
			}
		}
	}
	for _, model := range []string{"seedance", "other-seedance-2-0", "ep-123", "doubao-seedance-2-0-future", "dreamina-seedance-2-5-260628-hc"} {
		price, _ := svc.SeedanceVideoPricing(model, "720p", false)
		require.Nil(t, price, model)
	}
	price, _ := svc.SeedanceVideoPricing("doubao-seedance-2-6-261215", "480p", false)
	require.Nil(t, price)
}

func TestSeedanceOverrideFilePrecedesBothLists(t *testing.T) {
	const model = "doubao-seedance-2-0-260128"
	ps := &PricingService{pricingData: map[string]*LiteLLMModelPricing{model: {
		OutputCostPerToken: 0.00003, priceOverrides: domain.TokenPriceOverrides{Output: true},
	}}}
	svc := NewBillingService(nil, ps)
	for _, enabled := range []bool{true, false} {
		svc.SetCNYPricingSource(func() bool { return enabled })
		for _, withVideo := range []bool{true, false} {
			price, _ := svc.SeedanceVideoPricing(model, "1080p", withVideo)
			require.InDelta(t, 30e-6, price.OutputPricePerToken, 1e-12)
			require.True(t, price.PriceOverrides.Output)
		}
	}
}
