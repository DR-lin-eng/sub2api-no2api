package billing

import (
	"math"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// computeCacheCreationCost 计算缓存创建费用（支持 5m/1h 分类或标准计费）。
// multiplier 用于长上下文等场景下的整体价格缩放（普通调用传 1.0 即可）。
func (s *BillingService) ComputeCacheCreationCost(pricing *domain.ModelPricing, tokens domain.UsageTokens, price, multiplier float64) float64 {
	if cost, ok := OpenAICacheCreationTTLCost(pricing, tokens, price); ok {
		return cost * multiplier
	}
	if pricing.SupportsCacheBreakdown && (pricing.CacheCreation5mPrice > 0 || pricing.CacheCreation1hPrice > 0) {
		cacheCreation5mTokens, cacheCreation1hTokens := allocateCacheCreationBillingTokens(tokens)
		if cacheCreation5mTokens == 0 && cacheCreation1hTokens == 0 && tokens.CacheCreationTokens > 0 {
			// API 未返回 ephemeral 明细，回退到全部按 5m 单价计费
			return float64(tokens.CacheCreationTokens) * pricing.CacheCreation5mPrice * multiplier
		}
		return float64(cacheCreation5mTokens)*pricing.CacheCreation5mPrice*multiplier +
			float64(cacheCreation1hTokens)*pricing.CacheCreation1hPrice*multiplier
	}
	return float64(tokens.CacheCreationTokens) * price * multiplier
}

// openAICacheCreationTTLCost bills OpenAI 30m/12h writes. The two buckets are
// disjoint and must sum to the aggregate; anything else keeps the aggregate
// price. The 12h price follows the same tier ratio as the selected base price.
func OpenAICacheCreationTTLCost(pricing *domain.ModelPricing, tokens domain.UsageTokens, shortPrice float64) (float64, bool) {
	short, long := tokens.CacheCreation30mTokens, tokens.CacheCreation12hTokens
	if tokens.CacheCreationTokens <= 0 || short < 0 || long < 0 || (short == 0 && long == 0) || short+long != tokens.CacheCreationTokens {
		return 0, false
	}
	longPrice := shortPrice
	if pricing != nil && pricing.CacheCreation12hPricePerToken != nil {
		longPrice = *pricing.CacheCreation12hPricePerToken
		if pricing.CacheCreationPricePerToken > 0 {
			longPrice *= shortPrice / pricing.CacheCreationPricePerToken
		}
	}
	return float64(short)*shortPrice + float64(long)*longPrice, true
}

// applyChannelCacheWriteTTLPrices applies the optional per-lifetime channel
// cache-write prices. A flat cache_write_price without a 12h price keeps 12h
// writes at the flat price so existing operator cards bill unchanged.
func ApplyChannelCacheWriteTTLPrices(pricing *domain.ModelPricing, flat, oneHour, twelveHours *float64) {
	if pricing == nil {
		return
	}
	if oneHour != nil {
		if pricing.CacheCreation5mPrice <= 0 {
			pricing.CacheCreation5mPrice = pricing.CacheCreationPricePerToken
		}
		pricing.CacheCreation1hPrice = *oneHour
		pricing.SupportsCacheBreakdown = true
	}
	if twelveHours != nil {
		price := *twelveHours
		pricing.CacheCreation12hPricePerToken = &price
	} else if flat != nil {
		pricing.CacheCreation12hPricePerToken = nil
	}
}

// normalizeCacheCreationBreakdown caps contradictory 5m/1h details at the
// reported aggregate while retaining their ratio as closely as integer tokens
// allow. Providers occasionally send stale TTL details during a window switch;
// never bill more cache-write tokens than the aggregate usage.
func NormalizeCacheCreationBreakdown(tokens domain.UsageTokens) (int, int) {
	fiveMinutes := tokens.CacheCreation5mTokens
	oneHour := tokens.CacheCreation1hTokens
	aggregate := tokens.CacheCreationTokens
	if fiveMinutes < 0 {
		fiveMinutes = 0
	}
	if oneHour < 0 {
		oneHour = 0
	}
	if aggregate <= 0 || (fiveMinutes <= aggregate && oneHour <= aggregate-fiveMinutes) {
		return fiveMinutes, oneHour
	}

	detailTotal := float64(fiveMinutes) + float64(oneHour)
	normalizedFiveMinutes := math.Round(float64(aggregate) * float64(fiveMinutes) / detailTotal)
	if normalizedFiveMinutes >= float64(aggregate) {
		return aggregate, 0
	}
	fiveMinutes = int(normalizedFiveMinutes)
	return fiveMinutes, aggregate - fiveMinutes
}
