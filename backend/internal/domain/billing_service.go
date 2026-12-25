package domain

import (
	"time"
)

// UsageTokens 使用的token数量
type UsageTokens struct {
	ImageCacheReadTokens  int
	InputTokens           int
	ImageInputTokens      int
	OutputTokens          int
	CacheCreationTokens   int
	CacheReadTokens       int
	CacheCreation5mTokens int
	CacheCreation1hTokens int
	// OpenAI cache-write lifetimes; disjoint from the Anthropic 5m/1h buckets.
	CacheCreation30mTokens int
	CacheCreation12hTokens int
	ImageOutputTokens      int
}

// ModelPricing 模型价格配置（per-token价格，与LiteLLM格式一致）
type ModelPricing struct {
	CatalogAliasTarget string `json:"-" yaml:"-"`
	// priceOverrides 标记 pricing.override_file 显式写入的 token 单价；DeepSeek 默认价与峰谷倍率不改写。
	PriceOverrides                     TokenPriceOverrides `json:"-" yaml:"-"`
	ImageCacheReadPricePerToken        float64
	InputPricePerToken                 float64            // 每token输入价格 (USD)
	InputPricePerTokenPriority         float64            // priority service tier 下每token输入价格 (USD)
	ImageInputPricePerToken            float64            // 图片输入 token 价格 (USD)，用于多模态 embedding 等图文不同价场景；为 0 时回退到 InputPricePerToken
	OutputPricePerToken                float64            // 每token输出价格 (USD)
	OutputPricePerTokenPriority        float64            // priority service tier 下每token输出价格 (USD)
	CacheCreationPricePerToken         float64            // 缓存创建每token价格 (USD)
	CacheCreationPricePerTokenPriority float64            // priority service tier 下缓存创建每token价格 (USD)
	CacheCreationPriceExplicit         bool               // 是否由渠道/区间定价显式设定（为 true 时即使 == 0 也不回退）
	CacheReadPricePerToken             float64            // 缓存读取每token价格 (USD)
	CacheReadPricePerTokenPriority     float64            // priority service tier 下缓存读取每token价格 (USD)
	CacheCreation5mPrice               float64            // 5分钟缓存创建每token价格 (USD)
	CacheCreation1hPrice               float64            // 1小时缓存创建每token价格 (USD)
	CacheCreation12hPricePerToken      *float64           // OpenAI 12h 缓存写入价；nil 时沿用通用缓存写入价
	SupportsCacheBreakdown             bool               // 是否支持详细的缓存分类
	LongContextInputThreshold          int                // 超过阈值后按整次会话提升输入价格
	LongContextThresholdInclusive      bool               // 阈值是否包含等于边界（xAI >= 200k）
	LongContextInputMultiplier         float64            // 长上下文整次会话输入倍率
	LongContextOutputMultiplier        float64            // 长上下文整次会话输出倍率
	ImageOutputPricePerToken           float64            // 图片输出 token 价格 (USD)
	ImageOutputPriceExplicit           bool               // 是否由渠道定价显式设定（为 true 时即使 == 0 也不回退）
	ApplyServiceTierMultiplier         bool               // 渠道定价为 Standard 价，在最终成本上应用 priority/flex 倍率
	UltrafastCostMultiplier            float64            // 仅有官方 Ultrafast 价卡的模型使用；基于 Standard 价格
	FastMultiplierOverride             *float64           // 渠道显式 Fast(priority) 倍率；nil 时沿用默认倍率
	FlexMultiplierOverride             *float64           // 渠道显式 Flex 倍率；nil 时沿用默认倍率
	UltrafastMultiplierOverride        *float64           // 渠道显式 Ultrafast 倍率；nil 时沿用模型默认倍率
	ReasoningEffortMultipliers         map[string]float64 // 渠道按最终推理强度配置的倍率；只读共享，未配置的强度按 1 倍
}

// APIKeyRateLimitCacheData holds rate limit usage data cached in Redis.
type APIKeyRateLimitCacheData struct {
	Usage5h  float64 `json:"usage_5h"`
	Usage1d  float64 `json:"usage_1d"`
	Usage7d  float64 `json:"usage_7d"`
	Window5h int64   `json:"window_5h"` // unix timestamp, 0 = not started
	Window1d int64   `json:"window_1d"`
	Window7d int64   `json:"window_7d"`
}

// UserPlatformQuotaKey 标识一个 user×platform，用于脏集出入与批量读。
type UserPlatformQuotaKey struct {
	UserID   int64
	Platform string
}

type UserPlatformQuotaCacheEntry struct {
	DailyUsageUSD   float64
	WeeklyUsageUSD  float64
	MonthlyUsageUSD float64
	Version         int64
	SchemaVersion   int64

	// 以下字段仅在 SchemaVersion >= 1 时有效
	DailyLimitUSD   *float64
	WeeklyLimitUSD  *float64
	MonthlyLimitUSD *float64

	DailyWindowStart   *time.Time
	WeeklyWindowStart  *time.Time
	MonthlyWindowStart *time.Time
}
