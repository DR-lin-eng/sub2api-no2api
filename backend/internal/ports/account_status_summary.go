package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// AccountStatusSummaryRepository is an optional extension of AccountRepository
// to preserve compatibility with existing repository test doubles.
type AccountStatusSummaryRepository interface {
	GetAccountStatusSummary(ctx context.Context, filter domain.AccountStatusSummaryFilter) (*domain.AccountStatusSummary, error)
}

// AdminAccountStatusSummaryService is an optional extension of AdminService for
// the admin accounts KPI status summary bar.
type AdminAccountStatusSummaryService interface {
	GetAccountStatusSummary(ctx context.Context, filter domain.AccountStatusSummaryFilter) (*domain.AccountStatusSummary, error)
}
