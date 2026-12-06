package testutil

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func TestGroupPricing(input, output float64, models ...string) domain.ChannelModelPricing {
	return domain.ChannelModelPricing{
		Platform:    domain.PlatformAnthropic,
		Models:      models,
		BillingMode: domain.BillingModeToken,
		InputPrice:  &input,
		OutputPrice: &output,
	}
}
