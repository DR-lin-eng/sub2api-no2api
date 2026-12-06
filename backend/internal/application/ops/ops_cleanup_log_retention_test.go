//go:build unit

package ops

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestOpsSystemLogsUseRuntimeRetentionIndependently(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	svc := makeOverlayService(repo, config.OpsCleanupConfig{ErrorLogRetentionDays: 30})
	ctx := context.Background()
	require.Equal(t, 30, svc.systemLogRetentionDays(ctx, 30))
	require.NoError(t, repo.Set(ctx, domain.SettingKeyOpsRuntimeLogConfig, `{"retention_days":7,"redis_only":true}`))
	require.Equal(t, 7, svc.systemLogRetentionDays(ctx, 0), "error-log truncate must not discard retained system logs")
	require.NoError(t, repo.Set(ctx, domain.SettingKeyOpsRuntimeLogConfig, `{"retention_days":-1}`))
	require.Equal(t, 30, svc.systemLogRetentionDays(ctx, 30))
}

func TestOpsCleanupPartialOverlayPreservesUnspecifiedRetention(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	base := config.OpsCleanupConfig{Enabled: true, Schedule: "0 2 * * *", ErrorLogRetentionDays: 30, MinuteMetricsRetentionDays: 14, HourlyMetricsRetentionDays: 90}
	svc := makeOverlayService(repo, base)
	require.NoError(t, repo.Set(context.Background(), domain.SettingKeyOpsAdvancedSettings, `{"data_retention":{"cleanup_schedule":"0 3 * * *"}}`))
	svc.computeEffectiveLocked(context.Background())
	require.Equal(t, 30, svc.effective.ErrorLogRetentionDays)
	require.Equal(t, 14, svc.effective.MinuteMetricsRetentionDays)
	require.Equal(t, 90, svc.effective.HourlyMetricsRetentionDays)
	require.True(t, svc.effective.Enabled)
}
