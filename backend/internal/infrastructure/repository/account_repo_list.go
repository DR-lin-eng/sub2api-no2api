package repository

import (
	"context"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	dbaccount "github.com/DR-lin-eng/sub2api-no2api/ent/account"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type accountListFilterOptions struct {
	platform         string
	accountType      string
	status           string
	search           string
	groupID          int64
	privacyMode      string
	oauthQuotaFilter string
	excelBPSFilter   string
	planTypeFilter   string
}

func (r *accountRepository) buildFilteredAccountQuery(ctx context.Context, opts accountListFilterOptions) (*dbent.AccountQuery, error) {
	q := r.accountListFilteredQuery(ctx, opts.platform, opts.accountType, opts.status, opts.search, opts.groupID, opts.privacyMode)
	var err error
	if opts.oauthQuotaFilter != "" {
		q, err = applyOAuthQuotaFilter(q, opts.oauthQuotaFilter)
		if err != nil {
			return nil, err
		}
	}
	if opts.excelBPSFilter != "" {
		q, err = applyExcelBPSFilter(q, opts.excelBPSFilter)
		if err != nil {
			return nil, err
		}
	}
	if opts.planTypeFilter != "" {
		q, err = applyOAuthPlanTypeFilter(q, opts.planTypeFilter)
		if err != nil {
			return nil, err
		}
	}
	return q, nil
}

func (r *accountRepository) listAccountsPaginated(ctx context.Context, q *dbent.AccountQuery, params pagination.PaginationParams) ([]service.Account, *pagination.PaginationResult, error) {
	// Clone before Count so interceptor-appended predicates (SoftDeleteMixin's
	// deleted_at IS NULL) don't accumulate on the shared builder and pollute the
	// subsequent list query. Same pattern used in group_repo/promo_code_repo/user_repo
	// (P1-03 audit fix, commit 2588fa6a).
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, nil, err
	}

	accountsQuery := q.Offset(params.Offset()).Limit(params.Limit())
	for _, order := range accountListOrder(params) {
		accountsQuery = accountsQuery.Order(order)
	}

	accounts, err := accountsQuery.All(ctx)
	if err != nil {
		return nil, nil, err
	}

	outAccounts, err := r.accountsToService(ctx, accounts)
	if err != nil {
		return nil, nil, err
	}
	return outAccounts, paginationResultFromTotal(int64(total), params), nil
}

func (r *accountRepository) List(ctx context.Context, params pagination.PaginationParams) ([]service.Account, *pagination.PaginationResult, error) {
	return r.ListWithFilters(ctx, params, "", "", "", "", 0, "")
}

func (r *accountRepository) ListWithFilters(ctx context.Context, params pagination.PaginationParams, platform, accountType, status, search string, groupID int64, privacyMode string) ([]service.Account, *pagination.PaginationResult, error) {
	q, err := r.buildFilteredAccountQuery(ctx, accountListFilterOptions{
		platform:    platform,
		accountType: accountType,
		status:      status,
		search:      search,
		groupID:     groupID,
		privacyMode: privacyMode,
	})
	if err != nil {
		return nil, nil, err
	}
	return r.listAccountsPaginated(ctx, q, params)
}

func (r *accountRepository) ListWithFeatureFilters(
	ctx context.Context,
	params pagination.PaginationParams,
	platform, accountType, status, search string,
	groupID int64,
	privacyMode, oauthQuotaFilter, excelBPSFilter string,
) ([]service.Account, *pagination.PaginationResult, error) {
	q, err := r.buildFilteredAccountQuery(ctx, accountListFilterOptions{
		platform:         platform,
		accountType:      accountType,
		status:           status,
		search:           search,
		groupID:          groupID,
		privacyMode:      privacyMode,
		oauthQuotaFilter: oauthQuotaFilter,
		excelBPSFilter:   excelBPSFilter,
	})
	if err != nil {
		return nil, nil, err
	}
	return r.listAccountsPaginated(ctx, q, params)
}

func (r *accountRepository) ListWithPlanTypeFilters(
	ctx context.Context,
	params pagination.PaginationParams,
	platform, accountType, status, search string,
	groupID int64,
	privacyMode, oauthQuotaFilter, excelBPSFilter, planTypeFilter string,
) ([]service.Account, *pagination.PaginationResult, error) {
	q, err := r.buildFilteredAccountQuery(ctx, accountListFilterOptions{
		platform:         platform,
		accountType:      accountType,
		status:           status,
		search:           search,
		groupID:          groupID,
		privacyMode:      privacyMode,
		oauthQuotaFilter: oauthQuotaFilter,
		excelBPSFilter:   excelBPSFilter,
		planTypeFilter:   planTypeFilter,
	})
	if err != nil {
		return nil, nil, err
	}
	return r.listAccountsPaginated(ctx, q, params)
}

func (r *accountRepository) ListWithOAuthQuotaFilter(
	ctx context.Context,
	params pagination.PaginationParams,
	platform, accountType, status, search string,
	groupID int64,
	privacyMode, oauthQuotaFilter string,
) ([]service.Account, *pagination.PaginationResult, error) {
	q, err := r.buildFilteredAccountQuery(ctx, accountListFilterOptions{
		platform:         platform,
		accountType:      accountType,
		status:           status,
		search:           search,
		groupID:          groupID,
		privacyMode:      privacyMode,
		oauthQuotaFilter: oauthQuotaFilter,
	})
	if err != nil {
		return nil, nil, err
	}
	return r.listAccountsPaginated(ctx, q, params)
}

func (r *accountRepository) ListAllWithFilters(ctx context.Context, platform, accountType, status, search string, groupID int64, privacyMode string) ([]service.Account, error) {
	q, err := r.buildFilteredAccountQuery(ctx, accountListFilterOptions{
		platform:    platform,
		accountType: accountType,
		status:      status,
		search:      search,
		groupID:     groupID,
		privacyMode: privacyMode,
	})
	if err != nil {
		return nil, err
	}
	accounts, err := q.All(ctx)
	if err != nil {
		return nil, err
	}
	return r.accountsToService(ctx, accounts)
}

func (r *accountRepository) ListAllWithFeatureFilters(
	ctx context.Context,
	platform, accountType, status, search string,
	groupID int64,
	privacyMode, oauthQuotaFilter, excelBPSFilter string,
) ([]service.Account, error) {
	q, err := r.buildFilteredAccountQuery(ctx, accountListFilterOptions{
		platform:         platform,
		accountType:      accountType,
		status:           status,
		search:           search,
		groupID:          groupID,
		privacyMode:      privacyMode,
		oauthQuotaFilter: oauthQuotaFilter,
		excelBPSFilter:   excelBPSFilter,
	})
	if err != nil {
		return nil, err
	}
	accounts, err := q.All(ctx)
	if err != nil {
		return nil, err
	}
	return r.accountsToService(ctx, accounts)
}

func (r *accountRepository) ListAllWithPlanTypeFilters(
	ctx context.Context,
	platform, accountType, status, search string,
	groupID int64,
	privacyMode, oauthQuotaFilter, excelBPSFilter, planTypeFilter string,
) ([]service.Account, error) {
	q, err := r.buildFilteredAccountQuery(ctx, accountListFilterOptions{
		platform:         platform,
		accountType:      accountType,
		status:           status,
		search:           search,
		groupID:          groupID,
		privacyMode:      privacyMode,
		oauthQuotaFilter: oauthQuotaFilter,
		excelBPSFilter:   excelBPSFilter,
		planTypeFilter:   planTypeFilter,
	})
	if err != nil {
		return nil, err
	}
	accounts, err := q.All(ctx)
	if err != nil {
		return nil, err
	}
	return r.accountsToService(ctx, accounts)
}

func (r *accountRepository) ListAllWithOAuthQuotaFilter(
	ctx context.Context,
	platform, accountType, status, search string,
	groupID int64,
	privacyMode, oauthQuotaFilter string,
) ([]service.Account, error) {
	q, err := r.buildFilteredAccountQuery(ctx, accountListFilterOptions{
		platform:         platform,
		accountType:      accountType,
		status:           status,
		search:           search,
		groupID:          groupID,
		privacyMode:      privacyMode,
		oauthQuotaFilter: oauthQuotaFilter,
	})
	if err != nil {
		return nil, err
	}
	accounts, err := q.All(ctx)
	if err != nil {
		return nil, err
	}
	return r.accountsToService(ctx, accounts)
}

func (r *accountRepository) ListByGroup(ctx context.Context, groupID int64) ([]service.Account, error) {
	accounts, err := r.queryAccountsByGroup(ctx, groupID, accountGroupQueryOptions{
		status: service.StatusActive,
	})
	if err != nil {
		return nil, err
	}
	return accounts, nil
}

func (r *accountRepository) ListActive(ctx context.Context) ([]service.Account, error) {
	accounts, err := r.client.Account.Query().
		Where(dbaccount.StatusEQ(service.StatusActive)).
		Order(dbent.Asc(dbaccount.FieldPriority)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	return r.accountsToService(ctx, accounts)
}

func (r *accountRepository) ListByPlatform(ctx context.Context, platform string) ([]service.Account, error) {
	accounts, err := r.client.Account.Query().
		Where(
			dbaccount.PlatformEQ(platform),
			dbaccount.StatusEQ(service.StatusActive),
		).
		Order(dbent.Asc(dbaccount.FieldPriority)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	return r.accountsToService(ctx, accounts)
}
