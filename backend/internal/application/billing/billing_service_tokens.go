package billing

import (
	"fmt"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

// calculateTokenCost 按 token 区间计费
func (s *BillingService) calculateTokenCost(resolved *domain.ResolvedPricing, input CostInput) (*CostBreakdown, error) {
	totalContext := input.Tokens.InputTokens + input.Tokens.CacheCreationTokens + input.Tokens.CacheReadTokens

	pricing := input.Resolver.GetIntervalPricing(resolved, totalContext)
	if pricing == nil {
		return nil, fmt.Errorf("no pricing available for model: %s: %w", input.Model, ErrModelPricingUnavailable)
	}

	pricingAt := input.PricingAt
	if pricingAt.IsZero() {
		pricingAt = timezone.Now()
	}
	forceDefaultRates := resolved.Source == PricingSourceLiteLLM || resolved.Source == PricingSourceFallback
	policyModel := input.Model
	if forceDefaultRates && pricing.CatalogAliasTarget != "" {
		policyModel = pricing.CatalogAliasTarget
	}
	pricing = s.applyModelSpecificPricingPolicyEx(policyModel, pricing, forceDefaultRates, pricingAt)
	if forceDefaultRates && IsDeepSeekModel(policyModel) && !resolved.DeepSeekPeakPricingDisabled {
		if multiplier := s.deepseekPeakMultiplier(pricingAt); multiplier > 1 {
			cloned := *pricing
			if !cloned.PriceOverrides.Input {
				cloned.InputPricePerToken *= multiplier
			}
			if !cloned.PriceOverrides.Output {
				cloned.OutputPricePerToken *= multiplier
			}
			if !cloned.PriceOverrides.CacheRead {
				cloned.CacheReadPricePerToken *= multiplier
			}
			pricing = &cloned
		}
	}

	// 长上下文定价仅在无区间定价时应用（区间定价已包含上下文分层）
	applyLongCtx := len(resolved.Intervals) == 0 && !resolved.LongContextPricingDisabled && !input.DisableModelLongContextPricing
	if input.LongContextBillingEnabled != nil {
		applyLongCtx = applyLongCtx && *input.LongContextBillingEnabled
	}

	breakdown := s.ComputeTokenBreakdown(pricing, input.Tokens, input.RateMultiplier, input.ImageRateMultiplier, input.ServiceTier, applyLongCtx)
	ApplyCostBreakdownMultiplier(breakdown, resolvedChannelTimeMultiplier(resolved, input.PricingAt))
	ApplyCostBreakdownMultiplier(breakdown, domain.ReasoningEffortBillingMultiplier(input.ReasoningEffort, pricing.ReasoningEffortMultipliers))
	return breakdown, nil
}

// computeTokenBreakdown 是 token 计费的核心逻辑，由 calculateTokenCost 和 calculateCostInternal 共用。
// applyLongCtx 控制是否检查长上下文定价（区间定价已自含上下文分层，不需要额外应用）。
func (s *BillingService) ComputeTokenBreakdown(
	pricing *domain.ModelPricing, tokens domain.UsageTokens,
	rateMultiplier float64, imageRateMultiplier *float64, serviceTier string,
	applyLongCtx bool,
) *CostBreakdown {
	// 保存时强制 > 0；若仍有负数泄漏，按 0 处理避免按 1x 误扣。
	if rateMultiplier < 0 {
		rateMultiplier = 0
	}
	effectiveImageRateMultiplier := rateMultiplier
	if imageRateMultiplier != nil {
		effectiveImageRateMultiplier = *imageRateMultiplier
		if effectiveImageRateMultiplier < 0 {
			effectiveImageRateMultiplier = 0
		}
	}

	inputPrice := pricing.InputPricePerToken
	outputPrice := pricing.OutputPricePerToken
	cacheReadPrice := pricing.CacheReadPricePerToken
	cacheCreationPrice := pricing.CacheCreationPricePerToken
	cacheCreationMultiplier := 1.0
	tierMultiplier := 1.0

	if pricing.ApplyServiceTierMultiplier {
		tierMultiplier = serviceTierCostMultiplier(serviceTier)
	} else if usePriorityServiceTierPricing(serviceTier, pricing) {
		if pricing.InputPricePerTokenPriority > 0 {
			inputPrice = pricing.InputPricePerTokenPriority
		}
		if pricing.OutputPricePerTokenPriority > 0 {
			outputPrice = pricing.OutputPricePerTokenPriority
		}
		if pricing.CacheReadPricePerTokenPriority > 0 {
			cacheReadPrice = pricing.CacheReadPricePerTokenPriority
		}
		if pricing.CacheCreationPricePerTokenPriority > 0 {
			cacheCreationPrice = pricing.CacheCreationPricePerTokenPriority
		}
	} else {
		tierMultiplier = serviceTierCostMultiplier(serviceTier)
	}
	if NormalizeBillingServiceTier(serviceTier) == "ultrafast" && pricing.UltrafastCostMultiplier > 0 {
		tierMultiplier = pricing.UltrafastCostMultiplier
	}
	if override, ok := ChannelServiceTierMultiplierOverride(serviceTier, pricing); ok {
		// Overrides are relative to Standard: drop any priority price card already selected.
		inputPrice = pricing.InputPricePerToken
		outputPrice = pricing.OutputPricePerToken
		cacheReadPrice = pricing.CacheReadPricePerToken
		cacheCreationPrice = pricing.CacheCreationPricePerToken
		tierMultiplier = override
	}

	longContextPricingEligible := applyLongCtx && s.ShouldApplySessionLongContextPricing(tokens, pricing)
	var baselineCost *CostBreakdown
	if longContextPricingEligible {
		baselineCost = s.ComputeTokenBreakdown(pricing, tokens, rateMultiplier, imageRateMultiplier, serviceTier, false)
		inputPrice *= pricing.LongContextInputMultiplier
		outputPrice *= pricing.LongContextOutputMultiplier
		// 缓存读取本质上是输入侧的复用，应与 input 一同应用长上下文倍率；
		// 否则 cache hit 越多，少计的费用越多（见 #2293）。
		cacheReadPrice *= pricing.LongContextInputMultiplier
		// 缓存创建（cache_write）也是输入侧操作，三档价格（标准 / 5m / 1h）
		// 都通过 computeCacheCreationCost 直接读取 pricing.*，不会经过这里
		// 的倍率修改，因此显式向下传一个倍率，避免长上下文场景下被漏乘。
		cacheCreationMultiplier = pricing.LongContextInputMultiplier
	}

	bd := &CostBreakdown{}
	// 分离图片输入 token 与文本输入 token（多模态 embedding、图片编辑等图文不同价场景）。
	// InputCost 仅计文本输入，图片输入费用单独记入 ImageInputCost，便于对账；总额不变。
	// ImageInputTokens 为 0 时（绝大多数 chat/vision 流量）走原始单价路径，行为不变。
	if tokens.ImageInputTokens > 0 {
		imageInputTokens := tokens.ImageInputTokens
		textInputTokens := tokens.InputTokens - imageInputTokens
		if textInputTokens < 0 {
			textInputTokens = 0
			imageInputTokens = tokens.InputTokens
		}
		imageInputPrice := pricing.ImageInputPricePerToken
		if imageInputPrice == 0 {
			// 未配置图片输入档时回退到文本 input 价（已含 priority / 长上下文调整）
			imageInputPrice = inputPrice
		}
		bd.InputCost = float64(textInputTokens) * inputPrice
		bd.ImageInputCost = float64(imageInputTokens) * imageInputPrice
	} else {
		bd.InputCost = float64(tokens.InputTokens) * inputPrice
	}

	// 分离图片输出 token 与文本输出 token
	textOutputTokens := tokens.OutputTokens - tokens.ImageOutputTokens
	if textOutputTokens < 0 {
		textOutputTokens = 0
	}
	bd.OutputCost = float64(textOutputTokens) * outputPrice

	// 图片输出 token 费用（独立费率）
	if tokens.ImageOutputTokens > 0 {
		imgPrice := pricing.ImageOutputPricePerToken
		if imgPrice == 0 && !pricing.ImageOutputPriceExplicit {
			imgPrice = outputPrice
		}
		bd.ImageOutputCost = float64(tokens.ImageOutputTokens) * imgPrice
	}

	// 缓存创建费用
	bd.CacheCreationCost = s.ComputeCacheCreationCost(pricing, tokens, cacheCreationPrice, cacheCreationMultiplier)

	imageCached := min(max(tokens.ImageCacheReadTokens, 0), max(tokens.CacheReadTokens, 0))
	imageCachePrice := pricing.ImageCacheReadPricePerToken
	if imageCachePrice == 0 {
		imageCachePrice = cacheReadPrice
	}
	imageCacheCost := float64(imageCached) * imageCachePrice
	bd.CacheReadCost = float64(tokens.CacheReadTokens-imageCached)*cacheReadPrice + imageCacheCost

	if tierMultiplier != 1.0 {
		bd.InputCost *= tierMultiplier
		bd.ImageInputCost *= tierMultiplier
		bd.OutputCost *= tierMultiplier
		bd.ImageOutputCost *= tierMultiplier
		bd.CacheCreationCost *= tierMultiplier
		bd.CacheReadCost *= tierMultiplier
		imageCacheCost *= tierMultiplier
	}

	bd.TotalCost = bd.InputCost + bd.ImageInputCost + bd.OutputCost + bd.ImageOutputCost +
		bd.CacheCreationCost + bd.CacheReadCost
	nonImageCost := bd.InputCost + bd.OutputCost + bd.CacheCreationCost + bd.CacheReadCost - imageCacheCost
	imageCost := bd.ImageInputCost + bd.ImageOutputCost + imageCacheCost
	bd.ActualCost = nonImageCost*rateMultiplier + imageCost*effectiveImageRateMultiplier
	bd.LongContextBillingApplied = baselineCost != nil && bd.ActualCost > baselineCost.ActualCost

	return bd
}

// CalculateCost 计算使用费用
func (s *BillingService) CalculateCost(model string, tokens domain.UsageTokens, rateMultiplier float64) (*CostBreakdown, error) {
	return s.calculateCostInternal(model, tokens, rateMultiplier, "", nil)
}

func (s *BillingService) CalculateCostWithServiceTier(model string, tokens domain.UsageTokens, rateMultiplier float64, serviceTier string) (*CostBreakdown, error) {
	return s.calculateCostInternal(model, tokens, rateMultiplier, serviceTier, nil)
}

func (s *BillingService) calculateCostInternal(model string, tokens domain.UsageTokens, rateMultiplier float64, serviceTier string, channelPricing *domain.ChannelModelPricing) (*CostBreakdown, error) {
	return s.CalculateCostInternalWithPolicy(model, tokens, rateMultiplier, nil, serviceTier, channelPricing, true)
}

func (s *BillingService) CalculateCostInternalWithPolicy(
	model string,
	tokens domain.UsageTokens,
	rateMultiplier float64,
	imageRateMultiplier *float64,
	serviceTier string,
	channelPricing *domain.ChannelModelPricing,
	longContextBillingEnabled bool,
) (*CostBreakdown, error) {
	return s.calculateCostInternalWithPolicyAt(model, tokens, rateMultiplier, imageRateMultiplier, serviceTier, channelPricing, longContextBillingEnabled, time.Time{})
}

func (s *BillingService) calculateCostInternalWithPolicyAt(
	model string,
	tokens domain.UsageTokens,
	rateMultiplier float64,
	imageRateMultiplier *float64,
	serviceTier string,
	channelPricing *domain.ChannelModelPricing,
	longContextBillingEnabled bool,
	pricingAt time.Time,
) (*CostBreakdown, error) {
	if pricingAt.IsZero() {
		pricingAt = timezone.Now()
	}
	var pricing *domain.ModelPricing
	var err error
	if channelPricing != nil {
		pricing, err = s.GetModelPricingWithChannel(model, channelPricing)
		pricing = applyOpenAIUltrafastPricingPolicy(model, pricing, pricingAt)
	} else {
		pricing, err = s.GetModelPricingAt(model, pricingAt)
	}
	if err != nil {
		return nil, err
	}

	return s.ComputeTokenBreakdown(pricing, tokens, rateMultiplier, imageRateMultiplier, serviceTier, longContextBillingEnabled), nil
}

// CalculateCostWithConfig 使用配置中的默认倍率计算费用
func (s *BillingService) CalculateCostWithConfig(model string, tokens domain.UsageTokens) (*CostBreakdown, error) {
	multiplier := s.cfg.Default.RateMultiplier
	if multiplier <= 0 {
		multiplier = 1.0
	}
	return s.CalculateCost(model, tokens, multiplier)
}
