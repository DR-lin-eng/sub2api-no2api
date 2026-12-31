package billing

import (
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// calculatePerRequestCost 按次/图片计费
func (s *BillingService) calculatePerRequestCost(resolved *domain.ResolvedPricing, input CostInput) (*CostBreakdown, error) {
	units := input.UsageUnits
	if units <= 0 {
		count := input.RequestCount
		if count <= 0 {
			count = 1
		}
		units = float64(count)
	}

	var unitPrice float64

	if input.SizeTier != "" {
		unitPrice = input.Resolver.GetRequestTierPrice(resolved, input.SizeTier)
	}

	// 视频层级按分辨率命中、图片层级按尺寸命中，都不能按 token 上下文回退：
	// 回退会永远命中 min_tokens=0 的第一档，导致 2K 误用 1K、720p 误用 480p 的价格。
	if unitPrice == 0 && input.SizeTier == "" && resolved.Mode != domain.BillingModeVideo {
		totalContext := input.Tokens.InputTokens + input.Tokens.CacheCreationTokens + input.Tokens.CacheReadTokens
		unitPrice = input.Resolver.GetRequestTierPriceByContext(resolved, totalContext)
	}

	// 渠道按次定价的纯 token 区间（没有任何尺寸档位标签）允许按上下文命中：
	// 这类配置本来就没有尺寸档位可选，不存在跨档位取价。
	// 仅限渠道来源且非多模态分组；分组定价（含多模态强规范分组）不走这条路径，
	// 图片/视频仍必须精确命中档位，缺档位直接报缺价。
	if unitPrice == 0 && resolved.Mode != domain.BillingModeVideo &&
		channelContextTierAllowed(resolved, input.Group) {
		totalContext := input.Tokens.InputTokens + input.Tokens.CacheCreationTokens + input.Tokens.CacheReadTokens
		unitPrice = input.Resolver.GetRequestTierPriceByContext(resolved, totalContext)
	}

	// 回退到默认按次价格
	if unitPrice == 0 {
		multimodal := false
		if input.Group != nil {
			multimodal = domain.IsMultimodal(input.Group.Platform)
		} else if resolved.ChannelPricing != nil {
			multimodal = domain.IsMultimodal(resolved.ChannelPricing.Platform)
		}
		// multimodal 是逐模型定价分组，没有“默认价”：
		// 图片必须精确命中尺寸档位、视频必须精确命中分辨率档位，
		// 缺档位直接报缺价，不能按条目默认价或任何其它档位放行。
		if multimodal {
			return nil, fmt.Errorf("no price configured for tier %q: model=%s mode=%s", input.SizeTier, input.Model, resolved.Mode)
		}
		unitPrice = resolved.DefaultPerRequestPrice
	}

	totalCost := unitPrice * units
	actualCost := totalCost * input.RateMultiplier

	return &CostBreakdown{
		TotalCost:  totalCost,
		ActualCost: actualCost,
	}, nil
}

// channelContextTierAllowed 报告该定价是否属于“渠道来源、非多模态、且按次区间没有尺寸档位标签”的配置。
// 只有这种渠道按次定价才允许按 token 上下文命中区间价；分组定价保持强规范，不参与回退。
func channelContextTierAllowed(resolved *domain.ResolvedPricing, group *domain.Group) bool {
	if resolved == nil || resolved.ChannelPricing == nil || resolved.Source != PricingSourceChannel {
		return false
	}
	if group != nil && domain.IsMultimodal(group.Platform) {
		return false
	}
	if domain.IsMultimodal(resolved.ChannelPricing.Platform) {
		return false
	}
	return !requestTiersHaveLabels(resolved.RequestTiers)
}

// requestTiersHaveLabels 报告按次定价条目是否带有尺寸/分辨率档位标签。
// 带标签的条目必须精确命中档位，不能按 token 上下文回退到其它档位；
// 无标签条目通常表示纯 token 区间按次定价，允许按上下文命中。
func requestTiersHaveLabels(tiers []domain.PricingInterval) bool {
	for _, tier := range tiers {
		if strings.TrimSpace(tier.TierLabel) != "" {
			return true
		}
	}
	return false
}

// defaultSearchPricePer1k is xAI's list price for server-side web/X search
// and code execution: $5 per 1000 calls.
const defaultSearchPricePer1k = 5.0

// CalculateSearchCost bills xAI server-side search calls per 1000 calls.
// groupPricePer1k: nil uses defaultSearchPricePer1k, 0 is free.
func (s *BillingService) CalculateSearchCost(numCalls int, groupPricePer1k *float64, rateMultiplier float64) *CostBreakdown {
	if numCalls <= 0 {
		return &CostBreakdown{}
	}
	pricePer1k := defaultSearchPricePer1k
	if groupPricePer1k != nil {
		pricePer1k = *groupPricePer1k
	}
	if pricePer1k <= 0 {
		return &CostBreakdown{}
	}
	if rateMultiplier < 0 {
		rateMultiplier = 0
	}
	total := pricePer1k / 1000.0 * float64(numCalls)
	return &CostBreakdown{
		TotalCost:   total,
		ActualCost:  total * rateMultiplier,
		BillingMode: string(domain.BillingModePerRequest),
	}
}

// CalculateWebSearchCost 计算 Codex alpha/search 网页搜索按次费用。
// callCount: 搜索调用次数（每次请求为 1）
// groupPrice: 分组配置的单次价格（nil 表示使用默认价 0.01；0 表示免费）
// rateMultiplier: 分组费率倍数
func (s *BillingService) CalculateWebSearchCost(callCount int, groupPrice *float64, rateMultiplier float64) *CostBreakdown {
	if callCount <= 0 {
		return &CostBreakdown{}
	}
	unitPrice := defaultWebSearchPricePerCall
	if groupPrice != nil && *groupPrice >= 0 {
		unitPrice = *groupPrice
	}
	totalCost := unitPrice * float64(callCount)

	// 应用倍率（保存时强制 > 0；负数按 0 处理避免按 1x 误扣）
	if rateMultiplier < 0 {
		rateMultiplier = 0
	}
	return &CostBreakdown{
		TotalCost:   totalCost,
		ActualCost:  totalCost * rateMultiplier,
		BillingMode: string(domain.BillingModePerRequest),
	}
}

// GrokVoiceUnitPrice is the REST price in USD per million Unicode
// characters (tts) or per hour of audio (stt). Explicit prices take priority.
// https://docs.grok.com/developers/pricing#voice-pricing
func GrokVoiceUnitPrice(model string) float64 {
	switch model {
	case "tts":
		return 15
	case "stt":
		return 0.10
	}
	return 0
}
