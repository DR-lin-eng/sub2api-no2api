package repository

import (
	"context"
	"strings"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	dbaccount "github.com/DR-lin-eng/sub2api-no2api/ent/account"
	dbaccountgroup "github.com/DR-lin-eng/sub2api-no2api/ent/accountgroup"
	dbpredicate "github.com/DR-lin-eng/sub2api-no2api/ent/predicate"
	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/sqljson"
)

func (r *accountRepository) accountListFilteredQuery(ctx context.Context, platform, accountType, status, search string, groupID int64, privacyMode string) *dbent.AccountQuery {
	q := r.client.Account.Query()
	if scope, restricted := adminScopeAccountPredicate(ctx); restricted {
		q = q.Where(scope)
	}

	if platform != "" {
		q = q.Where(dbaccount.PlatformEQ(platform))
	}
	if accountType != "" {
		q = q.Where(dbaccount.TypeEQ(accountType))
	}
	if status != "" {
		q = q.Where(accountListStatusPredicates(status, time.Now())...)
	}
	if search != "" {
		q = q.Where(dbaccount.NameContainsFold(search))
	}
	if groupID == appscheduler.AccountListGroupUngrouped {
		q = q.Where(dbaccount.Not(dbaccount.HasAccountGroups()))
	} else if groupID > 0 {
		q = q.Where(dbaccount.HasAccountGroupsWith(dbaccountgroup.GroupIDEQ(groupID)))
	}
	if privacyMode != "" {
		q = q.Where(dbpredicate.Account(func(s *entsql.Selector) {
			path := sqljson.Path("privacy_mode")
			switch privacyMode {
			case appaccounts.AccountPrivacyModeUnsetFilter:
				s.Where(entsql.Or(
					entsql.Not(sqljson.HasKey(dbaccount.FieldExtra, path)),
					sqljson.ValueEQ(dbaccount.FieldExtra, "", path),
				))
			default:
				s.Where(sqljson.ValueEQ(dbaccount.FieldExtra, privacyMode, path))
			}
		}))
	}

	return q
}

func applyExcelBPSFilter(q *dbent.AccountQuery, filter string) (*dbent.AccountQuery, error) {
	normalized, err := appaccounts.NormalizeAccountExcelBPSFilter(filter)
	if err != nil {
		return nil, err
	}
	if normalized == "" {
		return q, nil
	}
	predicate := dbpredicate.Account(func(s *entsql.Selector) {
		typeColumn := s.C(dbaccount.FieldType)
		platformColumn := s.C(dbaccount.FieldPlatform)
		parentColumn := s.C(dbaccount.FieldParentAccountID)
		credentials := s.C(dbaccount.FieldCredentials)
		extra := s.C(dbaccount.FieldExtra)
		eligible := "(" + typeColumn + " = 'oauth' AND " + platformColumn + " = 'openai' AND " + parentColumn + " IS NULL" +
			" AND LOWER(BTRIM(COALESCE(" + credentials + "->>'auth_mode', ''))) NOT IN ('agentidentity', 'personalaccesstoken', 'personal_access_token', 'siwc')" +
			" AND LOWER(BTRIM(COALESCE(" + credentials + "->>'openai_auth_mode', ''))) NOT IN ('personalaccesstoken', 'personal_access_token'))"
		// Match Account.IsExcelBPSEnabled: only JSON booleans count. A
		// malformed new value falls back to the legacy boolean; a new false
		// explicitly overrides an old true after the JSONB merge update.
		enabled := "(CASE WHEN jsonb_typeof(" + extra + "->'excel_bps_enabled') = 'boolean' THEN " + extra + "->>'excel_bps_enabled' = 'true'" +
			" WHEN jsonb_typeof(" + extra + "->'openai_excel_bps') = 'boolean' THEN " + extra + "->>'openai_excel_bps' = 'true' ELSE FALSE END)"
		if normalized == appaccounts.AccountExcelBPSFilterDisabled {
			s.Where(entsql.ExprP(eligible + " AND NOT (" + enabled + ")"))
			return
		}
		s.Where(entsql.ExprP(eligible + " AND " + enabled))
	})
	return q.Where(predicate), nil
}

// applyOAuthPlanTypeFilter selects OpenAI OAuth accounts by the normalized
// credentials.plan_type value. Plan values are credentials data rather than a
// first-class account column, so this predicate must run before pagination.
func applyOAuthPlanTypeFilter(q *dbent.AccountQuery, filter string) (*dbent.AccountQuery, error) {
	normalized, err := appaccounts.NormalizeAccountOAuthPlanFilter(filter)
	if err != nil {
		return nil, err
	}
	if normalized == "" {
		return q, nil
	}

	// Normalize the common formatting variants seen in upstream plan labels.
	// The allowed values are produced by NormalizeAccountOAuthPlanFilter, so
	// interpolating the selected literals here cannot introduce SQL syntax.
	credentials := "credentials"
	planExpression := "LOWER(REPLACE(REPLACE(REPLACE(BTRIM(COALESCE(" + credentials + "->>'plan_type', '')), ' ', ''), '_', ''), '-', ''))"
	allowed := []string{"'" + normalized + "'"}
	if normalized == appaccounts.AccountOAuthPlanFilterPro {
		allowed = append(allowed, "'chatgptpro'")
	}
	predicate := dbpredicate.Account(func(s *entsql.Selector) {
		planColumn := s.C(dbaccount.FieldCredentials)
		expression := strings.Replace(planExpression, credentials, planColumn, 1)
		s.Where(entsql.ExprP(expression + " IN (" + strings.Join(allowed, ", ") + ")"))
	})
	return q.Where(
		dbaccount.PlatformEQ(domain.PlatformOpenAI),
		dbaccount.TypeEQ(domain.AccountTypeOAuth),
		predicate,
	), nil
}
