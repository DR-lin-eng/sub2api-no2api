package scheduler

import (
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func TestRateLimitGeminiUsageCacheBoundsAndExpiresEntries(t *testing.T) {
	service := &RateLimitService{usageCache: make(map[int64]*GeminiUsageCacheEntry)}
	now := time.Now()
	for accountID := int64(1); accountID <= geminiUsageCacheMaxEntries+1; accountID++ {
		service.setGeminiUsageTotals(accountID, now, now, domain.GeminiUsageTotals{})
	}
	if got := len(service.usageCache); got > geminiUsageCacheMaxEntries {
		t.Fatalf("expected at most %d entries, got %d", geminiUsageCacheMaxEntries, got)
	}

	service.usageCache[999999] = &GeminiUsageCacheEntry{windowStart: now, cachedAt: now.Add(-geminiPrecheckCacheTTL)}
	if _, ok := service.getGeminiUsageTotals(999999, now, now); ok {
		t.Fatal("expired Gemini usage cache unexpectedly hit")
	}
	if _, retained := service.usageCache[999999]; retained {
		t.Fatal("expired Gemini usage cache entry was retained")
	}
}
