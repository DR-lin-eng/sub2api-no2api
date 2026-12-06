package testutil

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func SchedulerScenarioAccount(id int64, platform, accountType string, priority int, lastUsedAt *time.Time) domain.Account {
	return domain.Account{
		ID:          id,
		Platform:    platform,
		Type:        accountType,
		Priority:    priority,
		LastUsedAt:  lastUsedAt,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
	}
}

func AccountPointers(accounts []domain.Account) []*domain.Account {
	result := make([]*domain.Account, 0, len(accounts))
	for i := range accounts {
		copyAccount := accounts[i]
		result = append(result, &copyAccount)
	}
	return result
}
