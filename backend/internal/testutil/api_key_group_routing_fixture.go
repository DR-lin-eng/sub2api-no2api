package testutil

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func ActiveRoutingGroup(id int64) *domain.Group {
	return &domain.Group{
		ID:               id,
		Name:             "group",
		Platform:         domain.PlatformOpenAI,
		Status:           domain.StatusActive,
		SubscriptionType: domain.SubscriptionTypeStandard,
		RateMultiplier:   1,
		Hydrated:         true,
	}
}

func RoutingAPIKey(first, second *domain.Group, firstCeiling *float64) *domain.APIKey {
	groupID := first.ID
	return &domain.APIKey{
		GroupID: &groupID,
		Group:   first,
		GroupBindings: []domain.APIKeyRuntimeGroupBinding{
			{
				APIKeyGroupBinding:      domain.APIKeyGroupBinding{GroupID: first.ID, MaxRateMultiplier: firstCeiling},
				Group:                   first,
				EffectiveRateMultiplier: first.RateMultiplier,
			},
			{
				APIKeyGroupBinding:      domain.APIKeyGroupBinding{GroupID: second.ID},
				Group:                   second,
				EffectiveRateMultiplier: second.RateMultiplier,
			},
		},
	}
}

func BindingGroupIDs(bindings []domain.APIKeyRuntimeGroupBinding) []int64 {
	out := make([]int64, 0, len(bindings))
	for i := range bindings {
		out = append(out, bindings[i].GroupID)
	}
	return out
}
