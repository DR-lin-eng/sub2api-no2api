package gemini

import (
	"math"
	"slices"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/geminicache"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// Gemini explicit cache storage list prices, USD per token per hour (Standard
// tier; storage price does not depend on context length).
// Sources: https://ai.google.dev/gemini-api/docs/pricing and Vertex AI pricing.
const (
	geminiProCacheStoragePrice        = 4.5e-6
	geminiFlashCacheStoragePrice      = 1e-6
	geminiFlashPromoCacheStoragePrice = 0.5e-6
)

// Exact model prefixes, most specific first; "<prefix>" or "<prefix>-..." match.
var geminiCacheStorageModelPrices = []struct {
	prefix string
	price  float64
}{
	{"gemini-3.8-flash-cyber", geminiFlashCacheStoragePrice},
	{"gemini-3.8-flash", geminiFlashPromoCacheStoragePrice},
	{"gemini-3.7-flash", geminiFlashPromoCacheStoragePrice},
	{"gemini-3.6-flash", geminiFlashPromoCacheStoragePrice},
	{"gemini-3.5-flash-lite", geminiFlashCacheStoragePrice},
	{"gemini-3.5-flash", geminiFlashCacheStoragePrice},
	{"gemini-3.1-flash-lite", geminiFlashCacheStoragePrice},
	{"gemini-3.1-pro", geminiProCacheStoragePrice},
	{"gemini-3-flash", geminiFlashCacheStoragePrice},
	{"gemini-3-pro", geminiProCacheStoragePrice},
	{"gemini-2.5-flash-lite", geminiFlashCacheStoragePrice},
	{"gemini-2.5-flash", geminiFlashCacheStoragePrice},
	{"gemini-2.5-pro", geminiProCacheStoragePrice},
	{"gemini-2.0-flash-lite", geminiFlashCacheStoragePrice},
	{"gemini-2.0-flash", geminiFlashCacheStoragePrice},
}

// GeminiCacheStoragePricePerTokenHour returns the built-in storage price, or
// 0 for models without a published storage price (storage is then free).
func GeminiCacheStoragePricePerTokenHour(model string) float64 {
	name := appbilling.LastSegment(strings.ToLower(strings.TrimSpace(model)))
	if !strings.HasPrefix(name, "gemini-") {
		return 0
	}
	parts := strings.Split(name, "-")
	lite := slices.Contains(parts, "lite")
	for _, entry := range geminiCacheStorageModelPrices {
		// Lite variants only match Lite entries, so 3.8-flash-lite never
		// inherits the 3.8 Flash promotional price.
		if lite != strings.HasSuffix(entry.prefix, "-lite") {
			continue
		}
		if name == entry.prefix || strings.HasPrefix(name, entry.prefix+"-") {
			return entry.price
		}
	}
	switch {
	case slices.Contains(parts, "pro"):
		return geminiProCacheStoragePrice
	case slices.Contains(parts, "flash"):
		return geminiFlashCacheStoragePrice
	}
	return 0
}

// GeminiCachedContentStorageTokenHours is the storage volume of tokens kept
// for ttl, the unit priced by GeminiCacheStoragePricePerTokenHour.
func GeminiCachedContentStorageTokenHours(tokens int64, ttl time.Duration) float64 {
	if tokens <= 0 || ttl <= 0 {
		return 0
	}
	return float64(tokens) * ttl.Hours()
}

// StorageBillingEnabled reports the default-off storage prepay opt-in.
func (s *GeminiCachedContentService) StorageBillingEnabled() bool {
	return s.Enabled() && s.cfg.Gateway.GeminiCachedContent.StorageBillingEnabled
}

// CreateUpstreamPriceMultiplier is the endpoint price multiplier of the cache
// creation tokens, taken from the location the cache was created in.
func (s *GeminiCachedContentService) CreateUpstreamPriceMultiplier(account *domain.Account, record *ports.GeminiCachedContent) float64 {
	if s == nil || record == nil {
		return 1
	}
	location, _ := geminicache.VertexUpstreamLocation(record.UpstreamName)
	return gatewayprotocol.VertexUpstreamPriceMultiplier(s.cfg, account, record.UpstreamModel, location)
}

// CreateStorageTokenHours is the storage prepaid by a new cache.
func (s *GeminiCachedContentService) CreateStorageTokenHours(record *ports.GeminiCachedContent) float64 {
	if !s.StorageBillingEnabled() || record == nil {
		return 0
	}
	return GeminiCachedContentStorageTokenHours(record.TotalTokenCount, record.ExpireTime.Sub(s.now()))
}

// ExtendStorageTokenHours is the storage a TTL extension adds; shortening
// the TTL does not refund prepaid storage.
func (s *GeminiCachedContentService) ExtendStorageTokenHours(record *ports.GeminiCachedContent, extension time.Duration) float64 {
	if !s.StorageBillingEnabled() || record == nil {
		return 0
	}
	return GeminiCachedContentStorageTokenHours(record.TotalTokenCount, extension)
}

// addGeminiCacheStorageCost folds prepaid storage into the cache creation
// cost column, so no usage-log schema change is needed.
func AddGeminiCacheStorageCost(cost *appbilling.CostBreakdown, result *domain.ForwardResult, billingModel string, multiplier float64) *appbilling.CostBreakdown {
	if result == nil || result.CacheStorageTokenHours <= 0 {
		return cost
	}
	// A custom billing alias has no storage price of its own, so fall back to
	// the model the cache actually lives on.
	price := 0.0
	for _, model := range []string{billingModel, result.UpstreamModel, result.Model} {
		if price = GeminiCacheStoragePricePerTokenHour(model); price > 0 {
			break
		}
	}
	storage := result.CacheStorageTokenHours * price
	if storage <= 0 || math.IsNaN(storage) || math.IsInf(storage, 0) {
		return cost
	}
	if cost == nil {
		cost = &appbilling.CostBreakdown{}
	}
	cost.CacheCreationCost += storage
	cost.TotalCost += storage
	cost.ActualCost += storage * multiplier
	return cost
}

// isGeminiCacheStorageOnly reports a TTL extension: storage is added but the
// model does not run, so no token or per-request model fee applies.
func IsGeminiCacheStorageOnly(result *domain.ForwardResult) bool {
	return result != nil && result.CacheStorageTokenHours > 0 && result.ImageCount == 0 &&
		result.Usage == (domain.ClaudeUsage{})
}
