package repository

import (
	"context"

	"entgo.io/ent/dialect/sql"
	dbaccount "github.com/DR-lin-eng/sub2api-no2api/ent/account"
	dbaccountgroup "github.com/DR-lin-eng/sub2api-no2api/ent/accountgroup"
	"github.com/DR-lin-eng/sub2api-no2api/ent/group"
	"github.com/DR-lin-eng/sub2api-no2api/ent/predicate"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
)

func sqlFalse(s *sql.Selector) { s.Where(sql.False()) }

// adminScopeAccountPredicate turns the resource policy of the calling admin API
// key into one SQL predicate, so pages and totals never include other accounts.
// Conditions stay inside their rule; rules are ORed. No rules matches nothing.
func adminScopeAccountPredicate(ctx context.Context) (predicate.Account, bool) {
	policy := adminaccess.PolicyFromContext(ctx)
	if policy == nil {
		return nil, false
	}
	rules := make([]predicate.Account, 0, len(policy.Rules))
	for _, rule := range policy.Rules {
		ownership := make([]predicate.Account, 0, 2)
		if rule.AllGroups {
			ownership = append(ownership, dbaccount.HasAccountGroups())
		} else if len(rule.GroupIDs) > 0 {
			ownership = append(ownership, dbaccount.HasAccountGroupsWith(dbaccountgroup.GroupIDIn(rule.GroupIDs...)))
		}
		if rule.IncludeUngrouped {
			ownership = append(ownership, dbaccount.Not(dbaccount.HasAccountGroups()))
		}
		if len(ownership) == 0 {
			continue
		}
		conditions := []predicate.Account{dbaccount.Or(ownership...)}
		if len(rule.AccountTypes) > 0 {
			conditions = append(conditions, dbaccount.TypeIn(rule.AccountTypes...))
		}
		if len(rule.Platforms) > 0 {
			conditions = append(conditions, dbaccount.PlatformIn(rule.Platforms...))
		}
		rules = append(rules, dbaccount.And(conditions...))
	}
	if len(rules) == 0 {
		return predicate.Account(sqlFalse), true
	}
	return dbaccount.Or(rules...), true
}

// adminScopeGroupPredicate limits group listings to groups covered by a rule.
func adminScopeGroupPredicate(ctx context.Context) (predicate.Group, bool) {
	policy := adminaccess.PolicyFromContext(ctx)
	if policy == nil {
		return nil, false
	}
	rules := make([]predicate.Group, 0, len(policy.Rules))
	for _, rule := range policy.Rules {
		conditions := make([]predicate.Group, 0, 2)
		if !rule.AllGroups {
			if len(rule.GroupIDs) == 0 {
				continue
			}
			conditions = append(conditions, group.IDIn(rule.GroupIDs...))
		}
		if len(rule.Platforms) > 0 {
			conditions = append(conditions, group.PlatformIn(rule.Platforms...))
		}
		if len(conditions) == 0 {
			// all_groups without a platform condition covers every group.
			return nil, false
		}
		rules = append(rules, group.And(conditions...))
	}
	if len(rules) == 0 {
		return predicate.Group(sqlFalse), true
	}
	return group.Or(rules...), true
}
