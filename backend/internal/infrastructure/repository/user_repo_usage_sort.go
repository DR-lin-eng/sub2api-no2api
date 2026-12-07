package repository

import (
	entsql "entgo.io/ent/dialect/sql"
	dbuser "github.com/DR-lin-eng/sub2api-no2api/ent/user"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
	"strings"
	"time"
)

// Only known usage columns may select an aggregate; arbitrary sort keys retain
// the existing ID fallback. "total" matches the displayed rolling 30-day cost.
func parseUserUsageSort(key string) (platform, metric string, ok bool) {
	for _, period := range []string{"today", "total"} {
		column, found := strings.CutSuffix(key, "_"+period)
		if !found {
			continue
		}
		switch column {
		case "usage":
			return "", period, true
		default:
			if platform, found := strings.CutPrefix(column, "usage_"); found && domain.IsConcretePlatform(platform) {
				return platform, period, true
			}
		}
	}
	return "", "", false
}

func userUsageOrder(platform, metric, sortOrder string, now time.Time) []func(*entsql.Selector) {
	return []func(*entsql.Selector){func(s *entsql.Selector) {
		eligible := s.Clone().Select(s.C(dbuser.FieldID))
		ul := entsql.Table("usage_logs").As("ul")
		usage := entsql.Select(ul.C("user_id")).
			AppendSelectExpr(entsql.Expr("SUM(ul.actual_cost) AS cost")).
			From(ul).
			Where(entsql.ExprP(usageLogSuccessFilterUL)).
			Where(entsql.In(ul.C("user_id"), eligible)).
			GroupBy(ul.C("user_id"))
		// Keep the same time boundaries and platform attribution as
		// GetBatchUserUsageStats, which supplies the values shown in the table.
		if metric == "today" {
			usage.Where(entsql.GTE(ul.C("created_at"), timezone.Today()))
		} else {
			usage.Where(entsql.GTE(ul.C("created_at"), now.AddDate(0, 0, -30))).
				Where(entsql.LT(ul.C("created_at"), now))
		}
		if platform != "" {
			g, a := entsql.Table("groups").As("g"), entsql.Table("accounts").As("a")
			usage.LeftJoin(g).On(g.C("id"), ul.C("group_id")).
				LeftJoin(a).On(a.C("id"), ul.C("account_id")).
				Where(entsql.P(func(b *entsql.Builder) {
					b.WriteString(usageLogEffectivePlatformExpr + " = ").Arg(platform)
				}))
		}
		usage.As("user_usage_sort")
		s.LeftJoin(usage).On(s.C(dbuser.FieldID), usage.C("user_id"))
		direction := "DESC"
		if sortOrder == pagination.SortOrderAsc {
			direction = "ASC"
		}
		// Aggregate before LIMIT/OFFSET, retaining zero-usage users and using
		// a unique tie-breaker so equal costs cannot shuffle across pages.
		s.OrderExpr(entsql.Expr("COALESCE(" + usage.C("cost") + ", 0) " + direction))
		s.OrderExpr(entsql.Expr(s.C(dbuser.FieldID) + " " + direction))
	}}
}
