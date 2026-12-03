package service

import (
	"context"
	"fmt"
)

// AccountStatusSummary holds per-status account counts under the current
// non-status filters (platform, type, group, search, privacy, OAuth quota/plan,
// Excel BPS) and caller resource scope.
type AccountStatusSummary struct {
	Total             int64 `json:"total"`
	Active            int64 `json:"active"`
	RateLimited       int64 `json:"rate_limited"`
	TempUnschedulable int64 `json:"temp_unschedulable"`
	Error             int64 `json:"error"`
	Unschedulable     int64 `json:"unschedulable"`
	Inactive          int64 `json:"inactive"`
}

// AccountStatusSummaryFilter carries the non-status list filter dimensions.
type AccountStatusSummaryFilter struct {
	Platform         string
	AccountType      string
	Search           string
	GroupID          int64
	PrivacyMode      string
	OAuthQuotaFilter string
	ExcelBPSFilter   string
	PlanTypeFilter   string
}

// AccountStatusSummaryRepository is an optional extension of AccountRepository
// to preserve compatibility with existing repository test doubles.
type AccountStatusSummaryRepository interface {
	GetAccountStatusSummary(ctx context.Context, filter AccountStatusSummaryFilter) (*AccountStatusSummary, error)
}

// AdminAccountStatusSummaryService is an optional extension of AdminService for
// the admin accounts KPI status summary bar.
type AdminAccountStatusSummaryService interface {
	GetAccountStatusSummary(ctx context.Context, filter AccountStatusSummaryFilter) (*AccountStatusSummary, error)
}

func (s *adminServiceImpl) GetAccountStatusSummary(
	ctx context.Context,
	filter AccountStatusSummaryFilter,
) (*AccountStatusSummary, error) {
	repo, ok := s.accountRepo.(AccountStatusSummaryRepository)
	if !ok {
		return nil, fmt.Errorf("account repository does not support status summary")
	}
	return repo.GetAccountStatusSummary(ctx, filter)
}
