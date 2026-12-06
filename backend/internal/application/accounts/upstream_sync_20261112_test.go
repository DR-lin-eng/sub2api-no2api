package accounts

import (
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestAntigravityProArgonCooldownDoesNotBlockFlash(t *testing.T) {
	for _, plan := range []string{"Pro", "g1-pro-tier", "Ultra", "unknown"} {
		account := &domain.Account{Platform: domain.PlatformAntigravity, Credentials: map[string]any{"plan_type": plan}}
		keys := domain.AntigravityModelRateLimitKeys(account, "gemini-4-argon-high")
		if plan == "Pro" || plan == "g1-pro-tier" {
			require.Contains(t, keys, domain.AntigravityArgonModelRateLimitKey)
			require.NotContains(t, keys, domain.AntigravityGeminiModelRateLimitKey)
		} else {
			require.Contains(t, keys, domain.AntigravityGeminiModelRateLimitKey)
		}
		require.Contains(t, domain.AntigravityModelRateLimitKeys(account, "gemini-3.8-flash"), domain.AntigravityGeminiModelRateLimitKey)
	}
	cache := &AccountUsageService{cache: NewUsageCache()}
	window := &domain.UsageProgress{RemainingSeconds: 7}
	cache.cache.antigravityCache.Store(int64(3), &antigravityUsageCache{usageInfo: &domain.UsageInfo{FiveHour: window}, timestamp: time.Now()})
	read, ok := cache.cachedAntigravityUsage(3, [32]byte{}, false)
	require.True(t, ok)
	read.FiveHour.RemainingSeconds = 999
	require.Equal(t, 7, window.RemainingSeconds)
	_, ok = cache.cachedAntigravityUsage(3, [32]byte{}, true)
	require.False(t, ok)
}
