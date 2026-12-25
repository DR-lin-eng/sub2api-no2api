package billing

import (
	"fmt"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const (
	deepseekFlashOffPeakInputPrice  = 1.5e-7
	DeepseekFlashOffPeakOutputPrice = 6.0e-7
	deepseekFlashOffPeakCacheRead   = 3e-9
	DeepseekProOffPeakInputPrice    = 6.6e-7
	DeepseekProOffPeakOutputPrice   = 1.98e-6
	DeepseekProOffPeakCacheRead     = 2.2e-8
)

// MiniMax M3 输入超过 512K tokens 时整次请求进入长上下文档位。
const minimaxM3LongContextInputThreshold = 512_000

func IsDeepSeekModel(model string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "deepseek-")
}

func isDeepSeekProModel(model string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(model)), "deepseek-v4-pro")
}

// deepseekPeakMultiplier applies the official peak window, treating the
// configured Beijing dates (Chinese public holidays) as off-peak all day.
func (s *BillingService) deepseekPeakMultiplier(now time.Time) float64 {
	if s != nil && s.cfg != nil && len(s.cfg.Pricing.DeepSeekOffPeakDates) > 0 {
		day := now.In(deepseekBeijingZone).Format(time.DateOnly)
		for _, date := range s.cfg.Pricing.DeepSeekOffPeakDates {
			if strings.TrimSpace(date) == day {
				return 1
			}
		}
	}
	return deepseekPeakMultiplierAt(now)
}

var deepseekBeijingZone = time.FixedZone("Asia/Shanghai", 8*60*60)

func deepseekPeakMultiplierAt(now time.Time) float64 {
	beijing := now.In(deepseekBeijingZone)
	switch beijing.Weekday() {
	case time.Saturday, time.Sunday:
		return 1
	}
	switch hour := now.UTC().Hour(); {
	case hour >= 1 && hour < 4, hour >= 6 && hour < 10:
		return 2
	default:
		return 1
	}
}

// DeepSeek Pro retains its Pro card at every date; peak pricing is applied separately.
func (s *BillingService) applyModelSpecificPricingPolicyEx(model string, pricing *domain.ModelPricing, forceDeepSeekRates bool, pricingAt time.Time) *domain.ModelPricing {
	if forceDeepSeekRates && pricing != nil && pricing.CatalogAliasTarget != "" {
		model = pricing.CatalogAliasTarget
	}
	if pricing == nil {
		return nil
	}
	if forceDeepSeekRates && IsDeepSeekModel(model) {
		cloned := *pricing
		inputPrice, outputPrice, cacheReadPrice := deepseekFlashOffPeakInputPrice, DeepseekFlashOffPeakOutputPrice, deepseekFlashOffPeakCacheRead
		if isDeepSeekProModel(model) {
			inputPrice, outputPrice, cacheReadPrice = DeepseekProOffPeakInputPrice, DeepseekProOffPeakOutputPrice, DeepseekProOffPeakCacheRead
		}
		if cny := s.cnyOfficialPricing(strings.ToLower(model)); cny != nil {
			inputPrice, outputPrice, cacheReadPrice = cny.InputPricePerToken, cny.OutputPricePerToken, cny.CacheReadPricePerToken
		}
		if !cloned.PriceOverrides.Input {
			cloned.InputPricePerToken = inputPrice
		}
		if !cloned.PriceOverrides.Output {
			cloned.OutputPricePerToken = outputPrice
		}
		if !cloned.PriceOverrides.CacheRead {
			cloned.CacheReadPricePerToken = cacheReadPrice
		}
		pricing = &cloned
	}
	pricing = applyHaiku55DefaultPolicy(model, pricing, forceDeepSeekRates)
	pricing = applyOpenAIUltrafastPricingPolicy(model, pricing, pricingAt)
	normalized := domain.NormalizeKnownOpenAICodexModel(model)
	isGPT6 := domain.IsOpenAIGPT6Model(normalized)
	isGPT56 := domain.IsOpenAIGPT56Model(normalized)
	usesLegacyLongContextPricing := usesOpenAILegacyLongContextPricing(normalized)
	if !isGPT6 && !isGPT56 && !usesLegacyLongContextPricing {
		return pricing
	}
	needsLongContextPolicy := (isGPT6 || isGPT56 || usesLegacyLongContextPricing) &&
		(pricing.LongContextInputThreshold <= 0 || pricing.LongContextInputMultiplier <= 0 || pricing.LongContextOutputMultiplier <= 0)
	needsCacheCreationPolicy := (isGPT6 || isGPT56) && !pricing.CacheCreationPriceExplicit && (pricing.CacheCreationPricePerToken <= 0 ||
		(pricing.InputPricePerTokenPriority > 0 && pricing.CacheCreationPricePerTokenPriority <= 0) ||
		pricing.CacheCreation12hPricePerToken == nil)
	if !needsLongContextPolicy && !needsCacheCreationPolicy {
		return pricing
	}
	cloned := *pricing
	if (isGPT6 || isGPT56) && !cloned.CacheCreationPriceExplicit {
		if cloned.CacheCreationPricePerToken <= 0 {
			cloned.CacheCreationPricePerToken = cloned.InputPricePerToken * 1.25
		}
		if cloned.CacheCreationPricePerTokenPriority <= 0 {
			cloned.CacheCreationPricePerTokenPriority = cloned.InputPricePerTokenPriority * 1.25
		}
		if cloned.CacheCreation12hPricePerToken == nil {
			price := cloned.InputPricePerToken * 2.5
			cloned.CacheCreation12hPricePerToken = &price
		}
	}
	if isGPT6 || isGPT56 || usesLegacyLongContextPricing {
		if cloned.LongContextInputThreshold <= 0 {
			cloned.LongContextInputThreshold = openAIGPT54LongContextInputThreshold
		}
		if cloned.LongContextInputMultiplier <= 0 {
			cloned.LongContextInputMultiplier = openAIGPT54LongContextInputMultiplier
		}
		if cloned.LongContextOutputMultiplier <= 0 {
			cloned.LongContextOutputMultiplier = openAIGPT54LongContextOutputMultiplier
		}
	}
	return &cloned
}

func (s *BillingService) ShouldApplySessionLongContextPricing(tokens domain.UsageTokens, pricing *domain.ModelPricing) bool {
	if pricing == nil || pricing.LongContextInputThreshold <= 0 {
		return false
	}
	if pricing.LongContextInputMultiplier <= 1 && pricing.LongContextOutputMultiplier <= 1 {
		return false
	}
	totalInputTokens := tokens.InputTokens + tokens.CacheCreationTokens + tokens.CacheReadTokens
	if pricing.LongContextThresholdInclusive {
		return totalInputTokens >= pricing.LongContextInputThreshold
	}
	return totalInputTokens > pricing.LongContextInputThreshold
}

func usesOpenAILegacyLongContextPricing(normalized string) bool {
	return normalized == "gpt-5.4" || normalized == "gpt-5.5" || normalized == "gpt-5.5-pro"
}

// CalculateCostWithLongContext 计算费用，支持长上下文双倍计费
// threshold: 阈值（如 200000），超过此值的部分按 extraMultiplier 倍计费
// extraMultiplier: 超出部分的倍率（如 2.0 表示双倍）
//
// 示例：缓存 210k + 输入 10k = 220k，阈值 200k，倍率 2.0
// 拆分为：范围内 (200k, 0) + 范围外 (10k, 10k)
// 范围内正常计费，范围外 × 2 计费
func (s *BillingService) CalculateCostWithLongContext(model string, tokens domain.UsageTokens, rateMultiplier float64, threshold int, extraMultiplier float64) (*CostBreakdown, error) {
	// 未启用长上下文计费，直接走正常计费
	if threshold <= 0 || extraMultiplier <= 1 {
		return s.CalculateCost(model, tokens, rateMultiplier)
	}

	// 计算总输入 token（缓存读取 + 新输入）
	total := tokens.CacheReadTokens + tokens.InputTokens
	if total <= threshold {
		return s.CalculateCost(model, tokens, rateMultiplier)
	}

	// 拆分成范围内和范围外
	var inRangeCacheTokens, inRangeInputTokens int
	var outRangeCacheTokens, outRangeInputTokens int

	if tokens.CacheReadTokens >= threshold {
		// 缓存已超过阈值：范围内只有缓存，范围外是超出的缓存+全部输入
		inRangeCacheTokens = threshold
		inRangeInputTokens = 0
		outRangeCacheTokens = tokens.CacheReadTokens - threshold
		outRangeInputTokens = tokens.InputTokens
	} else {
		// 缓存未超过阈值：范围内是全部缓存+部分输入，范围外是剩余输入
		inRangeCacheTokens = tokens.CacheReadTokens
		inRangeInputTokens = threshold - tokens.CacheReadTokens
		outRangeCacheTokens = 0
		outRangeInputTokens = tokens.InputTokens - inRangeInputTokens
	}

	// 范围内部分：正常计费
	inRangeTokens := domain.UsageTokens{
		InputTokens:           inRangeInputTokens,
		OutputTokens:          tokens.OutputTokens, // 输出只算一次
		CacheCreationTokens:   tokens.CacheCreationTokens,
		CacheReadTokens:       inRangeCacheTokens,
		CacheCreation5mTokens: tokens.CacheCreation5mTokens,
		CacheCreation1hTokens: tokens.CacheCreation1hTokens,
		ImageOutputTokens:     tokens.ImageOutputTokens,
	}
	// 旧边际规则自带长上下文加价，拆分后的各段不再叠加目录阶梯价。
	inRangeCost, err := s.CalculateCostInternalWithPolicy(model, inRangeTokens, rateMultiplier, nil, "", nil, false)
	if err != nil {
		return nil, err
	}

	// 范围外部分：× extraMultiplier 计费
	outRangeTokens := domain.UsageTokens{
		InputTokens:     outRangeInputTokens,
		CacheReadTokens: outRangeCacheTokens,
	}
	outRangeCost, err := s.CalculateCostInternalWithPolicy(model, outRangeTokens, rateMultiplier*extraMultiplier, nil, "", nil, false)
	if err != nil {
		return inRangeCost, fmt.Errorf("out-range cost: %w", err)
	}

	// 合并成本
	return &CostBreakdown{
		InputCost:                 inRangeCost.InputCost + outRangeCost.InputCost,
		ImageInputCost:            inRangeCost.ImageInputCost + outRangeCost.ImageInputCost,
		OutputCost:                inRangeCost.OutputCost,
		ImageOutputCost:           inRangeCost.ImageOutputCost,
		CacheCreationCost:         inRangeCost.CacheCreationCost,
		CacheReadCost:             inRangeCost.CacheReadCost + outRangeCost.CacheReadCost,
		TotalCost:                 inRangeCost.TotalCost + outRangeCost.TotalCost,
		ActualCost:                inRangeCost.ActualCost + outRangeCost.ActualCost,
		LongContextBillingApplied: outRangeCost.ActualCost > 0,
	}, nil
}
