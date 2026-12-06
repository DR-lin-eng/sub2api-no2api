package scheduler

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRolloverPassiveUsageClears(t *testing.T) {
	now := time.Now()
	future := now.Add(24 * time.Hour).Unix()
	past := now.Add(-time.Hour).Unix()
	weekly := []string{"passive_usage_7d_utilization", "passive_usage_7d_reset"}
	fable := []string{"passive_usage_7d_oi_utilization", "passive_usage_7d_oi_reset"}

	for _, tc := range []struct {
		name        string
		extra       map[string]any
		cleared     []string
		kept        []string
		clearSample bool
	}{
		{
			name:  "both current",
			extra: map[string]any{"passive_usage_7d_reset": future, "passive_usage_7d_oi_reset": float64(future)},
			kept:  append(weekly, fable...),
		},
		{
			name:    "weekly expired, fable current",
			extra:   map[string]any{"passive_usage_7d_reset": past, "passive_usage_7d_oi_reset": strconv.FormatInt(future, 10)},
			cleared: weekly,
			kept:    fable,
		},
		{
			name:        "reading without reset is stale",
			extra:       map[string]any{"passive_usage_7d_utilization": 0.4, "passive_usage_7d_oi_reset": nil},
			cleared:     append(weekly, fable...),
			clearSample: true,
		},
		{
			name:        "no extra",
			cleared:     append(weekly, fable...),
			clearSample: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updates := rolloverPassiveUsageClears(tc.extra, now)
			require.Contains(t, updates, "session_window_utilization")
			require.Nil(t, updates["session_window_utilization"])
			for _, key := range tc.cleared {
				value, present := updates[key]
				require.True(t, present, key)
				require.Nil(t, value, key)
			}
			for _, key := range tc.kept {
				require.NotContains(t, updates, key)
			}
			if tc.clearSample {
				require.Contains(t, updates, "passive_usage_sampled_at")
			} else {
				require.NotContains(t, updates, "passive_usage_sampled_at")
			}
		})
	}
}
