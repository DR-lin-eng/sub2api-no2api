package service

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/stretchr/testify/require"
)

func TestOpsScheduledReportDeliverySourceIDIncludesReportIdentity(t *testing.T) {
	report := &ops.OpsScheduledReport{Name: "日报", ReportType: "daily_summary", Schedule: "0 9 * * *"}
	sourceID := ops.OpsScheduledReportDeliverySourceID(report)
	require.Contains(t, sourceID, "daily_summary")
	require.Contains(t, sourceID, "日报")
	require.Contains(t, sourceID, "0 9 * * *")
	require.NotEqual(t, sourceID, ops.OpsScheduledReportDeliverySourceID(&ops.OpsScheduledReport{Name: "周报", ReportType: "weekly_summary", Schedule: "0 9 * * 1"}))
	require.Equal(t, "scheduled_report", ops.OpsScheduledReportDeliverySourceID(nil))
}
