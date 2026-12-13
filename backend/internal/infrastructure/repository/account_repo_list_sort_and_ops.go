package repository

import (
	"context"
	"errors"
	"strconv"
	"strings"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	dbaccount "github.com/DR-lin-eng/sub2api-no2api/ent/account"
	dbaccountgroup "github.com/DR-lin-eng/sub2api-no2api/ent/accountgroup"
	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	refreshrunner "github.com/DR-lin-eng/sub2api-no2api/internal/application/tokenrefresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pgsql"

	entsql "entgo.io/ent/dialect/sql"
)

// ListUpstreamBillingRateProjections keeps the periodic admin refresh off the
// full account hydration path. Only ID and extra are selected; credentials,
// proxy relations, groups, runtime counters, and usage data are not loaded.
func (r *accountRepository) ListUpstreamBillingRateProjections(
	ctx context.Context,
	params pagination.PaginationParams,
	filters appaccounts.UpstreamBillingRateListFilters,
) ([]appaccounts.UpstreamBillingRateProjection, int64, error) {
	q, err := r.buildFilteredAccountQuery(ctx, accountListFilterOptions{
		platform:         filters.Platform,
		accountType:      filters.AccountType,
		status:           filters.Status,
		search:           filters.Search,
		groupID:          filters.GroupID,
		privacyMode:      filters.PrivacyMode,
		oauthQuotaFilter: filters.OAuthQuotaFilter,
		excelBPSFilter:   filters.ExcelBPSFilter,
		planTypeFilter:   filters.PlanTypeFilter,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	accountsQuery := q.Select(dbaccount.FieldID, dbaccount.FieldExtra).Offset(params.Offset()).Limit(params.Limit())
	for _, order := range accountListOrder(params) {
		accountsQuery = accountsQuery.Order(order)
	}
	accounts, err := accountsQuery.All(ctx)
	if err != nil {
		return nil, 0, err
	}
	items := make([]appaccounts.UpstreamBillingRateProjection, 0, len(accounts))
	for _, account := range accounts {
		items = append(items, appaccounts.UpstreamBillingRateProjection{AccountID: account.ID, Extra: account.Extra})
	}
	return items, int64(total), nil
}

func (r *accountRepository) ListOpsAccountsForStats(ctx context.Context, platformFilter string, groupIDFilter *int64) ([]domain.Account, error) {
	if r == nil || r.client == nil {
		return []domain.Account{}, nil
	}

	q := r.client.Account.Query()
	if platformFilter = strings.TrimSpace(platformFilter); platformFilter != "" {
		q = q.Where(dbaccount.PlatformEQ(platformFilter))
	}
	if groupIDFilter != nil && *groupIDFilter > 0 {
		q = q.Where(dbaccount.HasAccountGroupsWith(dbaccountgroup.GroupIDEQ(*groupIDFilter)))
	}

	accounts, err := q.
		Select(
			dbaccount.FieldID,
			dbaccount.FieldName,
			dbaccount.FieldPlatform,
			dbaccount.FieldConcurrency,
			dbaccount.FieldLoadFactor,
			dbaccount.FieldStatus,
			dbaccount.FieldErrorMessage,
			dbaccount.FieldSchedulable,
			dbaccount.FieldRateLimitResetAt,
			dbaccount.FieldOverloadUntil,
			dbaccount.FieldTempUnschedulableUntil,
		).
		Order(dbent.Asc(dbaccount.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	return r.accountsToService(ctx, accounts)
}

// ListOAuthPlanExpiryAccounts returns the credential fields needed by the Ops
// OAuth subscription expiry card without hydrating proxies, groups, or other
// account runtime state. Shadow accounts are excluded because they do not own
// an independent OAuth subscription.
func (r *accountRepository) ListOAuthPlanExpiryAccounts(ctx context.Context, platformFilter string, groupIDFilter *int64) ([]domain.Account, error) {
	if r == nil || r.client == nil {
		return []domain.Account{}, nil
	}

	q := r.client.Account.Query().Where(
		dbaccount.DeletedAtIsNil(),
		dbaccount.TypeEQ(domain.AccountTypeOAuth),
		dbaccount.ParentAccountIDIsNil(),
	)
	if platformFilter = strings.ToLower(strings.TrimSpace(platformFilter)); platformFilter != "" {
		q = q.Where(dbaccount.PlatformEQ(platformFilter))
	}
	if groupIDFilter != nil && *groupIDFilter > 0 {
		q = q.Where(dbaccount.HasAccountGroupsWith(dbaccountgroup.GroupIDEQ(*groupIDFilter)))
	}

	accounts, err := q.
		Select(
			dbaccount.FieldID,
			dbaccount.FieldPlatform,
			dbaccount.FieldType,
			dbaccount.FieldCredentials,
			dbaccount.FieldParentAccountID,
		).
		Order(dbent.Asc(dbaccount.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]domain.Account, 0, len(accounts))
	for _, account := range accounts {
		mapped := accountEntityToService(account)
		if mapped != nil {
			out = append(out, *mapped)
		}
	}
	return out, nil
}

func accountListOrder(params pagination.PaginationParams) []func(*entsql.Selector) {
	sortBy := strings.ToLower(strings.TrimSpace(params.SortBy))
	sortOrder := params.NormalizedSortOrder(pagination.SortOrderAsc)
	if sortBy == "upstream_billing_rate" {
		direction := "ASC"
		tieOrder := entsql.Asc
		if sortOrder == pagination.SortOrderDesc {
			direction = "DESC"
			tieOrder = entsql.Desc
		}
		return []func(*entsql.Selector){func(s *entsql.Selector) {
			extra := s.C(dbaccount.FieldExtra)
			expression := upstreamBillingRateSortExpression(extra)
			s.OrderExpr(entsql.Expr(expression + " " + direction + " NULLS LAST"))
			s.OrderBy(tieOrder(s.C(dbaccount.FieldID)))
		}}
	}

	field := dbaccount.FieldName
	defaultOrder := true
	lastUsedSort := false
	switch sortBy {
	case "", "name":
		field = dbaccount.FieldName
	case "id":
		field = dbaccount.FieldID
		defaultOrder = false
	case "status":
		field = dbaccount.FieldStatus
		defaultOrder = false
	case "schedulable":
		field = dbaccount.FieldSchedulable
		defaultOrder = false
	case "priority":
		field = dbaccount.FieldPriority
		defaultOrder = false
	case "rate_multiplier":
		field = dbaccount.FieldRateMultiplier
		defaultOrder = false
	case "last_used_at":
		field = dbaccount.FieldLastUsedAt
		defaultOrder = false
		lastUsedSort = true
	case "expires_at":
		field = dbaccount.FieldExpiresAt
		defaultOrder = false
	case "created_at":
		field = dbaccount.FieldCreatedAt
		defaultOrder = false
	}

	// “从未使用”(NULL) 早于任何实际时间：升序置顶，降序沉底。
	if sortOrder == pagination.SortOrderDesc {
		if lastUsedSort {
			return []func(*entsql.Selector){
				entsql.OrderByField(field, entsql.OrderDesc(), entsql.OrderNullsLast()).ToFunc(),
				dbent.Desc(dbaccount.FieldID),
			}
		}
		return []func(*entsql.Selector){dbent.Desc(field), dbent.Desc(dbaccount.FieldID)}
	}
	if defaultOrder {
		return []func(*entsql.Selector){dbent.Asc(dbaccount.FieldName), dbent.Asc(dbaccount.FieldID)}
	}
	if lastUsedSort {
		return []func(*entsql.Selector){
			entsql.OrderByField(field, entsql.OrderNullsFirst()).ToFunc(),
			dbent.Asc(dbaccount.FieldID),
		}
	}
	return []func(*entsql.Selector){dbent.Asc(field), dbent.Asc(dbaccount.FieldID)}
}

func upstreamBillingRateSortExpression(extra string) string {
	status := extra + " #>> '{upstream_billing_probe,status}'"
	dataJSON := func(key string) string {
		return extra + " #> '{upstream_billing_probe,data," + key + "}'"
	}
	dataText := func(key string) string {
		return extra + " #>> '{upstream_billing_probe,data," + key + "}'"
	}

	effectiveJSON := dataJSON("effective_rate_multiplier")
	effective := dataText("effective_rate_multiplier")
	resolvedJSON := dataJSON("resolved_rate_multiplier")
	resolved := dataText("resolved_rate_multiplier")
	peakEnabledJSON := dataJSON("peak_rate_enabled")
	peakEnabled := dataText("peak_rate_enabled")
	peakMultiplierJSON := dataJSON("peak_rate_multiplier")
	peakMultiplier := dataText("peak_rate_multiplier")
	billingScope := dataText("billing_scope")
	timezoneJSON := dataJSON("timezone")
	timezoneName := dataText("timezone")
	startMinuteJSON := dataJSON(appsettings.UpstreamBillingProbePeakStartMinuteKey)
	startMinute := dataText(appsettings.UpstreamBillingProbePeakStartMinuteKey)
	endMinuteJSON := dataJSON(appsettings.UpstreamBillingProbePeakEndMinuteKey)
	endMinute := dataText(appsettings.UpstreamBillingProbePeakEndMinuteKey)
	sortVersion := dataText(appsettings.UpstreamBillingProbeSortMetadataVersionKey)
	resolvedRate := "(" + resolved + ")::double precision"
	peakRate := "(" + peakMultiplier + ")::double precision"
	localMinute := "(EXTRACT(HOUR FROM CURRENT_TIMESTAMP AT TIME ZONE (" + timezoneName + "))::integer * 60 + " +
		"EXTRACT(MINUTE FROM CURRENT_TIMESTAMP AT TIME ZONE (" + timezoneName + "))::integer)"
	normalizedSnapshot := sortVersion + " = '" + strconv.Itoa(appsettings.UpstreamBillingProbeSortMetadataVersion) + "' AND " +
		"jsonb_typeof(" + resolvedJSON + ") = 'number' AND jsonb_typeof(" + peakEnabledJSON + ") = 'boolean' AND " + billingScope + " = 'token'"
	validPeakMetadata := "jsonb_typeof(" + startMinuteJSON + ") = 'number' AND jsonb_typeof(" + endMinuteJSON + ") = 'number' AND " +
		"jsonb_typeof(" + peakMultiplierJSON + ") = 'number' AND jsonb_typeof(" + timezoneJSON + ") = 'string'"
	dynamicRate := "CASE " + peakEnabled + " WHEN 'false' THEN " + resolvedRate + " WHEN 'true' THEN CASE WHEN " + validPeakMetadata +
		" THEN " + resolvedRate + " * CASE WHEN " + localMinute + " >= (" + startMinute + ")::integer AND " + localMinute + " < (" + endMinute +
		")::integer THEN " + peakRate + " ELSE 1 END END END"

	// Legacy snapshots use the last observed effective rate until the next probe
	// stamps validated sort metadata. This keeps the transition query parallel
	// and avoids repeatedly validating clocks and timezones for every list row.
	return "CASE WHEN " + status + " IN ('ok', 'failed') THEN CASE WHEN " + normalizedSnapshot + " THEN " + dynamicRate +
		" WHEN jsonb_typeof(" + effectiveJSON + ") = 'number' THEN (" + effective + ")::double precision END END"
}

func (r *accountRepository) ListOAuthRefreshCandidatePage(ctx context.Context, options refreshrunner.OAuthRefreshPageOptions) (*refreshrunner.OAuthRefreshCandidatePage, error) {
	if r.sql == nil {
		return nil, errors.New("account repository SQL executor not configured")
	}
	if len(options.Platforms) == 0 {
		return nil, errors.New("oauth refresh candidate platforms cannot be empty")
	}
	if options.Limit <= 0 || options.Limit > 1000 {
		return nil, errors.New("oauth refresh candidate page limit must be between 1 and 1000")
	}

	// (cond) IS NOT TRUE 把 NULL 和 FALSE 都视为"可被刷新"。直接写
	// NOT (a AND b) 在 PG 三值逻辑下会把 a 或 b 为 NULL 的行（即绝大多数
	// 健康账号：temp_unschedulable_until=NULL）也排除，导致后台 token
	// 刷新工作器漏掉所有正常账号 → access_token 到期后请求开始 401。
	// Do not filter schedulable here: an active, manually paused OAuth account
	// still needs its access token refreshed for admin quota/usage probes. A
	// failed refresh is bounded by the retry-cooldown predicate below, while
	// permanently rejected accounts are excluded by status and credential state.
	query := `
		SELECT id
		FROM accounts
		WHERE deleted_at IS NULL
			AND platform = ANY($1)
			AND id > $2`
	if options.ActiveOnly {
		query += `
			AND status = 'active'`
	}
	if options.IncludeSetupToken {
		query += `
			AND type IN ('oauth', 'setup-token')`
	} else {
		query += `
			AND type = 'oauth'`
	}
	if options.RequireRefreshToken {
		query += `
			AND credentials ? 'refresh_token'
			AND btrim(credentials->>'refresh_token') <> ''`
	}
	if options.ExcludeRetryCooldown {
		query += `
			AND (
				temp_unschedulable_until > NOW()
				AND temp_unschedulable_reason LIKE 'token refresh retry exhausted:%'
			) IS NOT TRUE`
	}
	query += `
		ORDER BY id ASC
		LIMIT $3`

	rows, err := r.sql.QueryContext(ctx, query, pgsql.Array(options.Platforms), options.AfterID, options.Limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return &refreshrunner.OAuthRefreshCandidatePage{Accounts: []domain.Account{}}, nil
	}

	accounts, err := r.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	accountsByID := make(map[int64]*domain.Account, len(accounts))
	for _, account := range accounts {
		if account != nil {
			accountsByID[account.ID] = account
		}
	}
	out := make([]domain.Account, 0, len(accounts))
	for _, id := range ids {
		if account := accountsByID[id]; account != nil {
			out = append(out, *account)
		}
	}
	page := &refreshrunner.OAuthRefreshCandidatePage{
		Accounts: out,
		HasMore:  len(ids) == options.Limit,
	}
	if len(ids) > 0 {
		page.NextAfterID = ids[len(ids)-1]
	}
	return page, nil
}
