package repository

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAffiliateUserOverviewSQLIncludesMaturedFrozenQuota(t *testing.T) {
	query := strings.Join(strings.Fields(affiliateUserOverviewSQL), " ")

	require.Contains(t, query, "ua.aff_quota + COALESCE(matured.matured_frozen_quota, 0)")
	require.Contains(t, query, "frozen_until <= NOW()")
}

func TestAffiliateRecordQueriesUseLedgerAuditFields(t *testing.T) {
	source, err := os.ReadFile("affiliate_repo.go")
	require.NoError(t, err)
	content := string(source)

	require.Contains(t, content, "JOIN payment_orders po ON po.id = ual.source_order_id")
	require.Contains(t, content, "ual.amount::double precision")
	require.Contains(t, content, "ual.balance_after::double precision")
	require.NotContains(t, content, "parseAffiliateRebateAmount")
	require.NotContains(t, content, `"current_balance": "u.balance"`)
}

func TestAffiliateDashboardSQLTracksMaturedFrozenAndDebt(t *testing.T) {
	summary := strings.Join(strings.Fields(affiliateDashboardSummarySQL), " ")
	require.Contains(t, summary, "GREATEST(ua.aff_quota + COALESCE(m.matured_frozen, 0), 0)")
	require.Contains(t, summary, "GREATEST(-(ua.aff_quota + COALESCE(m.matured_frozen, 0)), 0)")
	require.Contains(t, summary, "GREATEST(ua.aff_frozen_quota - COALESCE(m.matured_frozen, 0), 0)")
	require.Contains(t, summary, "action = 'refund'")

	daily := strings.Join(strings.Fields(affiliateDashboardDailySQL), " ")
	require.Contains(t, daily, "AT TIME ZONE $1")
	require.Contains(t, daily, "FULL OUTER JOIN ledger_daily")
}
