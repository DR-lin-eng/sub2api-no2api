package testutil

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func NewProfitControlTestGroup(id int64, platform string) *domain.Group {
	return &domain.Group{
		ID:                   id,
		Name:                 "profit-control",
		Platform:             platform,
		RateMultiplier:       1,
		SubscriptionType:     domain.SubscriptionTypeStandard,
		Status:               domain.StatusActive,
		Hydrated:             true,
		ProfitControlEnabled: true,
	}
}

func Float64Pointer(value float64) *float64 {
	return &value
}
