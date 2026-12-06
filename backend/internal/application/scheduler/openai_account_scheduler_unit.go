//go:build unit

package scheduler

import (
	"math"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
)

// EnableOpenAIAdvancedSchedulerStickyWeightedForTest gives a serial handler test
// the advanced scheduler with sticky-weighted mode enabled, restoring exact prior state.
func EnableOpenAIAdvancedSchedulerStickyWeightedForTest(t testing.TB) {
	t.Helper()
	previous, _ := appsettings.OpenAIAdvancedSchedulerSettingCache.Load().(*appsettings.CachedOpenAIAdvancedSchedulerSetting)
	t.Cleanup(func() { appsettings.OpenAIAdvancedSchedulerSettingCache.Store(previous) })
	appsettings.OpenAIAdvancedSchedulerSettingCache.Store(&appsettings.CachedOpenAIAdvancedSchedulerSetting{
		Enabled:               true,
		StickyWeightedEnabled: true,
		ExpiresAt:             math.MaxInt64,
	})
}
