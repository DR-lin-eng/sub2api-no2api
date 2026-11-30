package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
)

const affiliateDashboardSummarySQL = `
WITH matured AS (
    SELECT user_id, COALESCE(SUM(GREATEST(amount - reversed_amount, 0)), 0)::double precision AS matured_frozen
    FROM user_affiliate_ledger
    WHERE action = 'accrue'
      AND frozen_until IS NOT NULL
      AND frozen_until <= NOW()
    GROUP BY user_id
),
user_pool AS (
    SELECT
        COUNT(*) FILTER (WHERE ua.inviter_id IS NOT NULL)::bigint AS total_invites,
        COUNT(DISTINCT ua.inviter_id) FILTER (WHERE ua.inviter_id IS NOT NULL)::bigint AS total_active_inviters,
        COUNT(*) FILTER (WHERE ua.inviter_id IS NOT NULL AND ua.created_at >= $1)::bigint AS period_invites,
        COUNT(*) FILTER (WHERE ua.inviter_id IS NOT NULL AND ua.created_at >= $2)::bigint AS today_invites,
        COUNT(*) FILTER (WHERE ua.aff_code_custom = true OR ua.aff_rebate_rate_percent IS NOT NULL)::bigint AS custom_users_count,
        COALESCE(SUM(ua.aff_history_quota), 0)::double precision AS total_history_quota,
        COALESCE(SUM(GREATEST(ua.aff_quota + COALESCE(m.matured_frozen, 0), 0)), 0)::double precision AS total_available_quota,
        COALESCE(SUM(GREATEST(-(ua.aff_quota + COALESCE(m.matured_frozen, 0)), 0)), 0)::double precision AS total_debt,
        COALESCE(SUM(GREATEST(ua.aff_frozen_quota - COALESCE(m.matured_frozen, 0), 0)), 0)::double precision AS total_frozen_quota
    FROM user_affiliates ua
    LEFT JOIN matured m ON m.user_id = ua.user_id
),
ledger_stats AS (
    SELECT
        COUNT(DISTINCT source_user_id) FILTER (WHERE action = 'accrue' AND source_user_id IS NOT NULL)::bigint AS total_rebated_invitees,
        COALESCE(SUM(amount) FILTER (WHERE action = 'transfer'), 0)::double precision AS total_transferred_amount,
        COALESCE(SUM(ABS(amount)) FILTER (WHERE action = 'refund'), 0)::double precision AS total_refunded_amount,
        COALESCE(SUM(amount) FILTER (WHERE action = 'accrue' AND created_at >= $1), 0)::double precision AS period_rebate_amount,
        COALESCE(SUM(amount) FILTER (WHERE action = 'accrue' AND created_at >= $2), 0)::double precision AS today_rebate_amount,
        COUNT(*) FILTER (WHERE action = 'accrue' AND created_at >= $1)::bigint AS period_rebate_count,
        COALESCE(SUM(amount) FILTER (WHERE action = 'transfer' AND created_at >= $1), 0)::double precision AS period_transfer_amount,
        COUNT(*) FILTER (WHERE action = 'transfer' AND created_at >= $1)::bigint AS period_transfer_count,
        COALESCE(SUM(ABS(amount)) FILTER (WHERE action = 'refund' AND created_at >= $1), 0)::double precision AS period_refunded_amount,
        COUNT(*) FILTER (WHERE action = 'refund' AND created_at >= $1)::bigint AS period_refunded_count
    FROM user_affiliate_ledger
),
order_stats AS (
    SELECT COALESCE(SUM(po.amount), 0)::double precision AS period_order_amount
    FROM user_affiliate_ledger ual
    JOIN payment_orders po ON po.id = ual.source_order_id
    WHERE ual.action = 'accrue'
      AND ual.source_order_id IS NOT NULL
      AND ual.created_at >= $1
)
SELECT
    up.total_invites,
    up.total_active_inviters,
    ls.total_rebated_invitees,
    up.total_history_quota,
    up.total_available_quota,
    up.total_frozen_quota,
    ls.total_transferred_amount,
    ls.total_refunded_amount,
    up.total_debt,
    up.custom_users_count,
    up.period_invites,
    up.today_invites,
    ls.period_rebate_amount,
    ls.today_rebate_amount,
    ls.period_rebate_count,
    ls.period_transfer_amount,
    ls.period_transfer_count,
    ls.period_refunded_amount,
    ls.period_refunded_count,
    os.period_order_amount
FROM user_pool up
CROSS JOIN ledger_stats ls
CROSS JOIN order_stats os`

const affiliateDashboardDailySQL = `
WITH invite_daily AS (
    SELECT TO_CHAR(created_at AT TIME ZONE $1, 'YYYY-MM-DD') AS day,
           COUNT(*)::bigint AS invite_count
    FROM user_affiliates
    WHERE inviter_id IS NOT NULL
      AND created_at >= $2
    GROUP BY 1
),
ledger_daily AS (
    SELECT TO_CHAR(created_at AT TIME ZONE $1, 'YYYY-MM-DD') AS day,
           COALESCE(SUM(amount) FILTER (WHERE action = 'accrue'), 0)::double precision AS rebate_amount,
           COUNT(*) FILTER (WHERE action = 'accrue')::bigint AS rebate_count,
           COALESCE(SUM(amount) FILTER (WHERE action = 'transfer'), 0)::double precision AS transfer_amount,
           COUNT(*) FILTER (WHERE action = 'transfer')::bigint AS transfer_count,
           COALESCE(SUM(ABS(amount)) FILTER (WHERE action = 'refund'), 0)::double precision AS refund_amount
    FROM user_affiliate_ledger
    WHERE created_at >= $2
    GROUP BY 1
)
SELECT COALESCE(i.day, l.day) AS day,
       COALESCE(i.invite_count, 0)::bigint,
       COALESCE(l.rebate_amount, 0)::double precision,
       COALESCE(l.rebate_count, 0)::bigint,
       COALESCE(l.transfer_amount, 0)::double precision,
       COALESCE(l.transfer_count, 0)::bigint,
       COALESCE(l.refund_amount, 0)::double precision
FROM invite_daily i
FULL OUTER JOIN ledger_daily l ON l.day = i.day
ORDER BY day ASC`

const affiliateDashboardTopInvitersBaseSQL = `
WITH matured AS (
    SELECT user_id, COALESCE(SUM(GREATEST(amount - reversed_amount, 0)), 0)::double precision AS matured_frozen
    FROM user_affiliate_ledger
    WHERE action = 'accrue'
      AND frozen_until IS NOT NULL
      AND frozen_until <= NOW()
    GROUP BY user_id
),
rebated_invitees AS (
    SELECT user_id, COUNT(DISTINCT source_user_id)::integer AS rebated_invitee_count
    FROM user_affiliate_ledger
    WHERE action = 'accrue' AND source_user_id IS NOT NULL
    GROUP BY user_id
),
period_invites AS (
    SELECT inviter_id AS user_id, COUNT(*)::bigint AS period_invites
    FROM user_affiliates
    WHERE inviter_id IS NOT NULL
      AND created_at >= $1
    GROUP BY inviter_id
),
period_rebates AS (
    SELECT user_id, COALESCE(SUM(amount), 0)::double precision AS period_rebate_amount
    FROM user_affiliate_ledger
    WHERE action = 'accrue'
      AND created_at >= $1
    GROUP BY user_id
)
SELECT
    ua.user_id,
    COALESCE(u.email, ''),
    COALESCE(u.username, ''),
    ua.aff_code,
    ua.aff_code_custom,
    ua.aff_rebate_rate_percent,
    ua.aff_count,
    COALESCE(ri.rebated_invitee_count, 0),
    COALESCE(pi.period_invites, 0)::bigint,
    COALESCE(pr.period_rebate_amount, 0)::double precision,
    ua.aff_history_quota::double precision,
    GREATEST(ua.aff_quota + COALESCE(m.matured_frozen, 0), 0)::double precision AS available_quota,
    GREATEST(ua.aff_frozen_quota - COALESCE(m.matured_frozen, 0), 0)::double precision AS frozen_quota,
    GREATEST(-(ua.aff_quota + COALESCE(m.matured_frozen, 0)), 0)::double precision AS debt
FROM user_affiliates ua
JOIN users u ON u.id = ua.user_id
LEFT JOIN matured m ON m.user_id = ua.user_id
LEFT JOIN rebated_invitees ri ON ri.user_id = ua.user_id
LEFT JOIN period_invites pi ON pi.user_id = ua.user_id
LEFT JOIN period_rebates pr ON pr.user_id = ua.user_id
WHERE ua.aff_count > 0 OR ua.aff_history_quota > 0`

func (r *affiliateRepository) GetAffiliateDashboard(ctx context.Context, req service.AffiliateDashboardRepoRequest) (*service.AffiliateDashboard, error) {
	client := clientFromContext(ctx, r.client)

	dashboard := &service.AffiliateDashboard{
		DailySeries:          make([]service.AffiliateDashboardDailyPoint, 0, req.Days),
		TopInvitersByRebate:  make([]service.AffiliateDashboardTopInviter, 0),
		TopInvitersByInvites: make([]service.AffiliateDashboardTopInviter, 0),
	}

	if err := queryAffiliateDashboardSummary(ctx, client, req, &dashboard.Summary); err != nil {
		return nil, fmt.Errorf("query affiliate dashboard summary: %w", err)
	}

	daily, err := queryAffiliateDashboardDaily(ctx, client, req)
	if err != nil {
		return nil, fmt.Errorf("query affiliate dashboard daily series: %w", err)
	}
	dashboard.DailySeries = daily

	topByRebate, err := queryAffiliateDashboardTopInviters(
		ctx,
		client,
		req,
		"ORDER BY ua.aff_history_quota DESC, pr.period_rebate_amount DESC NULLS LAST, ua.aff_count DESC, ua.user_id ASC",
	)
	if err != nil {
		return nil, fmt.Errorf("query top affiliate inviters by rebate: %w", err)
	}
	dashboard.TopInvitersByRebate = topByRebate

	topByInvites, err := queryAffiliateDashboardTopInviters(
		ctx,
		client,
		req,
		"ORDER BY ua.aff_count DESC, pi.period_invites DESC NULLS LAST, ua.aff_history_quota DESC, ua.user_id ASC",
	)
	if err != nil {
		return nil, fmt.Errorf("query top affiliate inviters by invites: %w", err)
	}
	dashboard.TopInvitersByInvites = topByInvites

	return dashboard, nil
}

func queryAffiliateDashboardSummary(
	ctx context.Context,
	client affiliateQueryExecer,
	req service.AffiliateDashboardRepoRequest,
	out *service.AffiliateDashboardSummary,
) error {
	rows, err := client.QueryContext(ctx, affiliateDashboardSummarySQL, req.WindowStart, req.TodayStart)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	if !rows.Next() {
		return rows.Err()
	}

	if err := rows.Scan(
		&out.TotalInvites,
		&out.TotalActiveInviters,
		&out.TotalRebatedInvitees,
		&out.TotalHistoryQuota,
		&out.TotalAvailableQuota,
		&out.TotalFrozenQuota,
		&out.TotalTransferredAmount,
		&out.TotalRefundedAmount,
		&out.TotalDebt,
		&out.CustomUsersCount,
		&out.PeriodInvites,
		&out.TodayInvites,
		&out.PeriodRebateAmount,
		&out.TodayRebateAmount,
		&out.PeriodRebateCount,
		&out.PeriodTransferAmount,
		&out.PeriodTransferCount,
		&out.PeriodRefundedAmount,
		&out.PeriodRefundedCount,
		&out.PeriodOrderAmount,
	); err != nil {
		return err
	}
	return rows.Err()
}

func queryAffiliateDashboardDaily(
	ctx context.Context,
	client affiliateQueryExecer,
	req service.AffiliateDashboardRepoRequest,
) ([]service.AffiliateDashboardDailyPoint, error) {
	rows, err := client.QueryContext(ctx, affiliateDashboardDailySQL, req.Timezone, req.WindowStart)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	points := make([]service.AffiliateDashboardDailyPoint, 0, req.Days)
	for rows.Next() {
		var p service.AffiliateDashboardDailyPoint
		if err := rows.Scan(
			&p.Date,
			&p.InviteCount,
			&p.RebateAmount,
			&p.RebateCount,
			&p.TransferAmount,
			&p.TransferCount,
			&p.RefundAmount,
		); err != nil {
			return nil, err
		}
		points = append(points, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return points, nil
}

func queryAffiliateDashboardTopInviters(
	ctx context.Context,
	client affiliateQueryExecer,
	req service.AffiliateDashboardRepoRequest,
	orderClause string,
) ([]service.AffiliateDashboardTopInviter, error) {
	query := affiliateDashboardTopInvitersBaseSQL + "\n" + orderClause + "\nLIMIT $2"
	rows, err := client.QueryContext(ctx, query, req.WindowStart, req.TopLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.AffiliateDashboardTopInviter, 0, req.TopLimit)
	for rows.Next() {
		var item service.AffiliateDashboardTopInviter
		var customRate sql.NullFloat64
		if err := rows.Scan(
			&item.UserID,
			&item.Email,
			&item.Username,
			&item.AffCode,
			&item.AffCodeCustom,
			&customRate,
			&item.InvitedCount,
			&item.RebatedInviteeCount,
			&item.PeriodInvites,
			&item.PeriodRebateAmount,
			&item.HistoryQuota,
			&item.AvailableQuota,
			&item.FrozenQuota,
			&item.Debt,
		); err != nil {
			return nil, err
		}
		if customRate.Valid {
			v := customRate.Float64
			item.CustomRebateRate = &v
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
