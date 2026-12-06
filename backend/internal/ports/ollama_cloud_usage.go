package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type OllamaCloudUsageRepository interface {
	ListOllamaCloudUsageGroupAccounts(context.Context, []*domain.Account) ([]domain.Account, error)
	SaveOllamaCloudUsageSession(context.Context, *domain.Account, string, bool) error
	DeleteOllamaCloudUsageSession(context.Context, *domain.Account) error
	SetOllamaCloudUsageAutoRefresh(context.Context, *domain.Account, bool) error
	UpdateOllamaCloudUsageSnapshot(context.Context, *domain.Account, *domain.OllamaCloudUsageSnapshot) error
	DisableOllamaCloudUsageAutoRefresh(context.Context, *domain.Account) error
	ListDueOllamaCloudUsageAccounts(context.Context, time.Time, time.Duration, time.Duration, int) ([]domain.Account, error)
}
