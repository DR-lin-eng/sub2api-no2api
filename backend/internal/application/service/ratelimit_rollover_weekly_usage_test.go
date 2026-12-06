package service

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strconv"
	"testing"
	"time"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

// applyExtraCalls applies UpdateExtra calls the way the JSONB merge does:
// a nil value is stored as JSON null.
func applyExtraCalls(extra map[string]any, calls []testutil.UeCall) map[string]any {
	merged := maps.Clone(extra)
	for _, call := range calls {
		maps.Copy(merged, call.Updates)
	}
	return merged
}

// A Fable-exhausted account stops receiving Fable requests, so its non-Fable
// responses carry 5h and 7d headers but no 7d_oi. A 5h rollover must keep the
// still-current 7d F reading instead of erasing it until the weekly reset.
func TestUpdateSessionWindow_RolloverKeepsCurrentWeeklyReadings(t *testing.T) {
	now := time.Now()
	weeklyReset := now.Add(72 * time.Hour).Unix()
	expiredEnd := now.Add(-time.Minute)
	extra := map[string]any{
		"session_window_utilization":      1.0,
		"passive_usage_7d_utilization":    0.7,
		"passive_usage_7d_reset":          float64(weeklyReset), // as decoded from JSONB
		"passive_usage_7d_oi_utilization": 1.0,
		"passive_usage_7d_oi_reset":       json.Number(strconv.FormatInt(weeklyReset, 10)),
		"passive_usage_sampled_at":        now.Add(-time.Hour).UTC().Format(time.RFC3339),
	}
	account := &Account{ID: 7, Platform: PlatformAnthropic, Type: AccountTypeSetupToken, SessionWindowEnd: &expiredEnd, Extra: extra}

	headers := http.Header{}
	headers.Set("anthropic-ratelimit-unified-5h-status", "allowed")
	headers.Set("anthropic-ratelimit-unified-5h-reset", strconv.FormatInt(now.Add(5*time.Hour).Unix(), 10))
	headers.Set("anthropic-ratelimit-unified-5h-utilization", "0.05")
	headers.Set("anthropic-ratelimit-unified-7d-utilization", "0.71")
	headers.Set("anthropic-ratelimit-unified-7d-reset", strconv.FormatInt(weeklyReset, 10))

	repo := &testutil.SessionWindowMockRepo{}
	newRateLimitServiceForTest(repo).UpdateSessionWindow(context.Background(), account, headers)

	require.Len(t, repo.UpdateExtraCalls, 2, "rollover clear, then the new sample")
	require.Equal(t, map[string]any{"session_window_utilization": nil}, repo.UpdateExtraCalls[0].Updates)

	merged := applyExtraCalls(extra, repo.UpdateExtraCalls)
	require.Equal(t, 0.05, merged["session_window_utilization"])
	require.Equal(t, 0.71, merged["passive_usage_7d_utilization"])
	require.Equal(t, 1.0, merged["passive_usage_7d_oi_utilization"], "7d F reading must survive a non-Fable rollover")
	require.Equal(t, json.Number(strconv.FormatInt(weeklyReset, 10)), merged["passive_usage_7d_oi_reset"])
	require.NotNil(t, merged["passive_usage_sampled_at"])

	fable := appaccounts.BuildPassiveUsageWindow(merged, "passive_usage_7d_oi_utilization", "passive_usage_7d_oi_reset")
	require.NotNil(t, fable)
	require.Equal(t, 100.0, fable.Utilization)
}
