package repository

import (
	"context"
	"time"

	dbaccount "github.com/DR-lin-eng/sub2api-no2api/ent/account"
	dbpredicate "github.com/DR-lin-eng/sub2api-no2api/ent/predicate"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
)

// accountListStatusPredicates centralizes the exact status bucket predicates
// shared by paginated account listing and the status KPI summary endpoint so
// bucket counts and filtered lists never drift.
func accountListStatusPredicates(status string, now time.Time) []dbpredicate.Account {
	switch status {
	case "":
		return nil
	case service.StatusActive:
		return []dbpredicate.Account{
			dbaccount.StatusEQ(status),
			dbaccount.SchedulableEQ(true),
			schedulableRateLimitPredicate(now),
			schedulableTempUnschedulablePredicate(),
		}
	case "rate_limited":
		return []dbpredicate.Account{
			dbaccount.StatusEQ(service.StatusActive),
			dbaccount.RateLimitResetAtGT(now),
			codexPrewarmContinuationDisabledAccountPredicate(),
			schedulableTempUnschedulablePredicate(),
		}
	case "temp_unschedulable":
		return []dbpredicate.Account{
			dbaccount.StatusEQ(service.StatusActive),
			activeHardTempUnschedulablePredicate(),
		}
	case "unschedulable":
		return []dbpredicate.Account{
			dbaccount.StatusEQ(service.StatusActive),
			dbaccount.SchedulableEQ(false),
			schedulableRateLimitPredicate(now),
			schedulableTempUnschedulablePredicate(),
		}
	default:
		return []dbpredicate.Account{
			dbaccount.StatusEQ(status),
		}
	}
}

func (r *accountRepository) GetAccountStatusSummary(
	ctx context.Context,
	filter service.AccountStatusSummaryFilter,
) (*service.AccountStatusSummary, error) {
	baseQuery := r.accountListFilteredQuery(
		ctx,
		filter.Platform,
		filter.AccountType,
		"",
		filter.Search,
		filter.GroupID,
		filter.PrivacyMode,
	)

	var err error
	if filter.OAuthQuotaFilter != "" {
		baseQuery, err = applyOAuthQuotaFilter(baseQuery, filter.OAuthQuotaFilter)
		if err != nil {
			return nil, err
		}
	}
	if filter.ExcelBPSFilter != "" {
		baseQuery, err = applyExcelBPSFilter(baseQuery, filter.ExcelBPSFilter)
		if err != nil {
			return nil, err
		}
	}
	if filter.PlanTypeFilter != "" {
		baseQuery, err = applyOAuthPlanTypeFilter(baseQuery, filter.PlanTypeFilter)
		if err != nil {
			return nil, err
		}
	}

	total, err := baseQuery.Clone().Count(ctx)
	if err != nil {
		return nil, err
	}
	summary := &service.AccountStatusSummary{
		Total: int64(total),
	}
	if total == 0 {
		return summary, nil
	}

	now := time.Now()
	countBucket := func(status string) (int64, error) {
		n, countErr := baseQuery.Clone().Where(accountListStatusPredicates(status, now)...).Count(ctx)
		if countErr != nil {
			return 0, countErr
		}
		return int64(n), nil
	}

	if summary.Active, err = countBucket(service.StatusActive); err != nil {
		return nil, err
	}
	if summary.RateLimited, err = countBucket("rate_limited"); err != nil {
		return nil, err
	}
	if summary.TempUnschedulable, err = countBucket("temp_unschedulable"); err != nil {
		return nil, err
	}
	if summary.Error, err = countBucket(service.StatusError); err != nil {
		return nil, err
	}
	if summary.Unschedulable, err = countBucket("unschedulable"); err != nil {
		return nil, err
	}
	if summary.Inactive, err = countBucket("inactive"); err != nil {
		return nil, err
	}

	return summary, nil
}
