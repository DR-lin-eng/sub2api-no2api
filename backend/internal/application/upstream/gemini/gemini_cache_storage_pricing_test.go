//go:build unit

package gemini

import (
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

func TestGeminiCacheStoragePricePerTokenHour(t *testing.T) {
	for model, want := range map[string]float64{
		"gemini-2.5-pro":                     4.5e-6,
		"models/gemini-3.8-flash":            0.5e-6,
		"gemini-3.8-flash-lite":              1e-6,
		"gemini-3.8-flash-cyber":             1e-6,
		"gemini-2.0-flash-lite-001":          1e-6,
		"gemini-3.1-pro-preview-customtools": 4.5e-6,
		"gemini-pro-latest":                  4.5e-6,
		"gemini-embedding-001":               0,
		"claude-sonnet":                      0,
	} {
		require.InDelta(t, want, GeminiCacheStoragePricePerTokenHour(model), 1e-15, model)
	}
}

func TestGeminiCachedContentStorageBillingDefaultOff(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	record := &ports.GeminiCachedContent{PublicID: "abc", TotalTokenCount: 1_000_000, Model: "gemini-2.5-pro", ExpireTime: now.Add(2 * time.Hour)}
	cfg := &config.Config{}
	cfg.Gateway.GeminiCachedContent.Enabled = true
	svc := &GeminiCachedContentService{repo: &geminiCachedContentRepoFake{}, cfg: cfg, now: func() time.Time { return now }}
	require.Zero(t, svc.CreateStorageTokenHours(record))
	require.Zero(t, svc.ExtendStorageTokenHours(record, time.Hour))

	cfg.Gateway.GeminiCachedContent.StorageBillingEnabled = true
	require.InDelta(t, 2_000_000, svc.CreateStorageTokenHours(record), 1e-6)
	require.InDelta(t, 1_000_000, svc.ExtendStorageTokenHours(record, time.Hour), 1e-6)
	require.Zero(t, svc.ExtendStorageTokenHours(record, -time.Hour), "shortening never refunds")

	ext := GeminiCachedContentExtendResult(record, time.Second, 1_000_000)
	require.Equal(t, "gcache:extend:abc:1800007200", ext.RequestID)
	require.Zero(t, ext.Usage.CacheCreationInputTokens)
}

func TestAddGeminiCacheStorageCost(t *testing.T) {
	result := &domain.ForwardResult{CacheStorageTokenHours: 2_000_000, Model: "gemini-2.5-pro"}
	cost := AddGeminiCacheStorageCost(&appbilling.CostBreakdown{CacheCreationCost: 1, TotalCost: 1, ActualCost: 1.5}, result, "gemini-2.5-pro", 1.5)
	require.InDelta(t, 10, cost.CacheCreationCost, 1e-9)
	require.InDelta(t, 10, cost.TotalCost, 1e-9)
	require.InDelta(t, 15, cost.ActualCost, 1e-9)

	untouched := &appbilling.CostBreakdown{TotalCost: 1}
	require.Same(t, untouched, AddGeminiCacheStorageCost(untouched, &domain.ForwardResult{}, "gemini-2.5-pro", 1))
	require.InDelta(t, 10, AddGeminiCacheStorageCost(&appbilling.CostBreakdown{TotalCost: 1}, result, "custom-alias", 1).TotalCost, 1e-9)
	unpriced := &domain.ForwardResult{CacheStorageTokenHours: 2_000_000, Model: "custom-alias"}
	require.InDelta(t, 1, AddGeminiCacheStorageCost(&appbilling.CostBreakdown{TotalCost: 1}, unpriced, "custom-alias", 1).TotalCost, 1e-9)
	require.True(t, IsGeminiCacheStorageOnly(result))
	require.False(t, IsGeminiCacheStorageOnly(&domain.ForwardResult{CacheStorageTokenHours: 1, Usage: domain.ClaudeUsage{CacheCreationInputTokens: 5}}))
}
