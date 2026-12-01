package service

import (
	"context"
	"log/slog"
	"strings"
)

// PricingSource 定价来源标识
const (
	PricingSourceGroup    = "group"
	PricingSourceChannel  = "channel"
	PricingSourceLiteLLM  = "litellm"
	PricingSourceFallback = "fallback"
)

// ResolvedPricing 统一定价解析结果
type ResolvedPricing struct {
	// Mode 计费模式
	Mode BillingMode

	// Token 模式：基础定价（来自 LiteLLM 或 fallback）
	BasePricing *ModelPricing

	// Token 模式：区间定价列表（如有，覆盖 BasePricing 中的对应字段）
	Intervals []PricingInterval

	// 按次/图片模式：分层定价
	RequestTiers []PricingInterval

	// 按次/图片模式：默认价格（未命中层级时使用）
	DefaultPerRequestPrice float64

	// 来源标识
	Source string // "channel", "litellm", "fallback"

	// 是否支持缓存细分
	SupportsCacheBreakdown bool

	// 渠道定价原始配置（用于区间模式下获取 ImageOutputPrice）
	channelPricing *ChannelModelPricing

	longContextPricingDisabled  bool
	deepSeekPeakPricingDisabled bool
}

// ModelPricingResolver 统一模型定价解析器。
// 解析链：Group → Channel → LiteLLM → Fallback。
type ModelPricingResolver struct {
	channelService *ChannelService
	billingService *BillingService
}

// NewModelPricingResolver 创建定价解析器实例
func NewModelPricingResolver(channelService *ChannelService, billingService *BillingService) *ModelPricingResolver {
	return &ModelPricingResolver{
		channelService: channelService,
		billingService: billingService,
	}
}

// PricingInput 定价解析输入
type PricingInput struct {
	Model   string
	GroupID *int64 // nil 表示不检查渠道
	Group   *Group
}

// Resolve 解析模型定价。
// 1. 获取基础定价（LiteLLM → Fallback）
// 2. 如果指定了 GroupID，查找渠道定价并覆盖
func (r *ModelPricingResolver) Resolve(ctx context.Context, input PricingInput) *ResolvedPricing {
	groupPricing := input.Group.modelPricingFor(input.Model)
	if groupPricing != nil {
		mode := groupPricing.BillingMode
		if mode == "" {
			mode = BillingModeToken
		}
		if mode != BillingModeToken {
			resolved := r.resolveConfiguredPricing(groupPricing, input.Model, PricingSourceGroup)
			resolved.longContextPricingDisabled = input.Group != nil && !input.Group.LongContextPricingEnabled
			resolved.deepSeekPeakPricingDisabled = input.Group != nil && !input.Group.DeepSeekPeakPricingEnabled
			return resolved
		}
	}

	var chPricing *ChannelModelPricing
	if input.GroupID != nil && r.channelService != nil {
		chPricing = r.channelService.GetChannelModelPricing(ctx, *input.GroupID, input.Model)
		if chPricing != nil && groupPricing == nil {
			mode := chPricing.BillingMode
			if mode == "" {
				mode = BillingModeToken
			}
			if mode == BillingModePerRequest || mode == BillingModeImage || mode == BillingModeVideo {
				resolved := &ResolvedPricing{
					Mode:           mode,
					Source:         PricingSourceChannel,
					channelPricing: chPricing,
				}
				r.applyRequestTierOverrides(chPricing, resolved)
				return resolved
			}
		}
	}

	// 1. 获取基础定价
	basePricing, source := r.resolveBasePricing(input.Model)

	resolved := &ResolvedPricing{
		Mode:                   BillingModeToken,
		BasePricing:            basePricing,
		Source:                 source,
		SupportsCacheBreakdown: basePricing != nil && basePricing.SupportsCacheBreakdown,
	}
	resolved.longContextPricingDisabled = input.Group != nil && !input.Group.LongContextPricingEnabled
	resolved.deepSeekPeakPricingDisabled = input.Group != nil && !input.Group.DeepSeekPeakPricingEnabled

	// 2. 如果有渠道定价，应用覆盖。chPricing 已在函数入口查询，
	// 不再对无渠道定价的常规请求重复读取同一缓存。
	if chPricing != nil && (chPricing.BillingMode == "" || chPricing.BillingMode == BillingModeToken) {
		resolved.Source = PricingSourceChannel
		resolved.channelPricing = chPricing
		r.applyTokenOverrides(chPricing, resolved)
	}
	if groupPricing != nil {
		// A group token card replaces the base tier while retaining any higher
		// channel tiers and the built-in long-context metadata.
		dropChannelBaseTier(resolved)
		resolved.Source = PricingSourceGroup
		resolved.channelPricing = groupPricing
		r.applyTokenOverrides(groupPricing, resolved)
	}
	if resolved.longContextPricingDisabled && len(resolved.Intervals) > 0 {
		if groupPricing != nil {
			resolved.Intervals = nil
		} else {
			r.applyFirstTokenTier(resolved, chPricing)
		}
	}

	return resolved
}

func (r *ModelPricingResolver) resolveConfiguredPricing(config *ChannelModelPricing, model, source string) *ResolvedPricing {
	mode := config.BillingMode
	if mode == "" {
		mode = BillingModeToken
	}
	resolved := &ResolvedPricing{Mode: mode, Source: source, channelPricing: config}
	if mode == BillingModePerRequest || mode == BillingModeImage || mode == BillingModeVideo {
		r.applyRequestTierOverrides(config, resolved)
		return resolved
	}
	resolved.BasePricing, _ = r.resolveBasePricing(model)
	resolved.SupportsCacheBreakdown = resolved.BasePricing != nil && resolved.BasePricing.SupportsCacheBreakdown
	r.applyTokenOverrides(config, resolved)
	return resolved
}

// dropChannelBaseTier lets a group flat token card replace a channel's
// explicit (0, max] base tier while preserving higher long-context tiers.
func dropChannelBaseTier(resolved *ResolvedPricing) {
	if resolved == nil || len(resolved.Intervals) == 0 {
		return
	}
	baseIndex := 0
	for i := 1; i < len(resolved.Intervals); i++ {
		if resolved.Intervals[i].MinTokens < resolved.Intervals[baseIndex].MinTokens {
			baseIndex = i
		}
	}
	if resolved.Intervals[baseIndex].MinTokens != 0 {
		return
	}
	resolved.Intervals = append(resolved.Intervals[:baseIndex], resolved.Intervals[baseIndex+1:]...)
}

func (r *ModelPricingResolver) applyFirstTokenTier(resolved *ResolvedPricing, config *ChannelModelPricing) {
	if resolved == nil || config == nil || len(resolved.Intervals) == 0 {
		return
	}
	first := resolved.Intervals[0]
	for i := 1; i < len(resolved.Intervals); i++ {
		if resolved.Intervals[i].MinTokens < first.MinTokens {
			first = resolved.Intervals[i]
		}
	}
	resolved.BasePricing = intervalToModelPricing(&first, resolved.SupportsCacheBreakdown, config, resolved.BasePricing)
	resolved.Intervals = nil
}

// resolveBasePricing 从 LiteLLM 或 Fallback 获取基础定价
func (r *ModelPricingResolver) resolveBasePricing(model string) (*ModelPricing, string) {
	pricing, err := r.billingService.GetModelPricing(model)
	if err != nil {
		slog.Debug("failed to get model pricing from LiteLLM, using fallback",
			"model", model, "error", err)
		return nil, PricingSourceFallback
	}
	return pricing, PricingSourceLiteLLM
}

// applyTokenOverrides 应用 token 模式的渠道覆盖
func (r *ModelPricingResolver) applyTokenOverrides(chPricing *ChannelModelPricing, resolved *ResolvedPricing) {
	// 过滤掉所有价格字段都为空的无效 interval
	validIntervals := filterValidIntervals(chPricing.Intervals)

	// Matching intervals have priority; outside them the explicit flat channel/group prices still apply.
	if len(validIntervals) > 0 {
		resolved.Intervals = validIntervals
	}
	if resolved.BasePricing == nil {
		resolved.BasePricing = &ModelPricing{}
	} else {
		// 防止修改 fallbackPrices 中的共享指针
		cloned := *resolved.BasePricing
		resolved.BasePricing = &cloned
	}

	// 渠道仅配置 Standard 价格；保留上游价格元数据，由计费核心在最终成本上应用档位倍率。
	if len(validIntervals) == 0 || chPricing.InputPrice != nil || chPricing.OutputPrice != nil ||
		chPricing.CacheWritePrice != nil || chPricing.CacheWrite1hPrice != nil || chPricing.CacheWrite12hPrice != nil || chPricing.CacheReadPrice != nil {
		resolved.BasePricing.ApplyServiceTierMultiplier = true
	}

	if chPricing.InputPrice != nil {
		resolved.BasePricing.InputPricePerToken = *chPricing.InputPrice
	}
	if chPricing.OutputPrice != nil {
		resolved.BasePricing.OutputPricePerToken = *chPricing.OutputPrice
	}
	if chPricing.CacheWritePrice != nil {
		resolved.BasePricing.CacheCreationPricePerToken = *chPricing.CacheWritePrice
		resolved.BasePricing.CacheCreationPriceExplicit = true
		resolved.BasePricing.CacheCreation5mPrice = *chPricing.CacheWritePrice
		resolved.BasePricing.CacheCreation1hPrice = *chPricing.CacheWritePrice
	}
	applyChannelCacheWriteTTLPrices(resolved.BasePricing, chPricing.CacheWritePrice, chPricing.CacheWrite1hPrice, chPricing.CacheWrite12hPrice)
	applyChannelServiceTierMultipliers(resolved.BasePricing, chPricing.FastMultiplier, chPricing.FlexMultiplier, chPricing.UltrafastMultiplier)
	resolved.BasePricing.ReasoningEffortMultipliers = chPricing.ReasoningEffortMultipliers
	if chPricing.CacheReadPrice != nil {
		resolved.BasePricing.CacheReadPricePerToken = *chPricing.CacheReadPrice
	}
	applyChannelImagePriceOverrides(chPricing, resolved.BasePricing)
}

// applyChannelImagePriceOverrides 应用渠道图片输入/输出价。渠道填写（含 0）时覆盖目录价，
// 图片输出同时标记 Explicit（显式 0 即免费）。留空时：
//   - 默认（旧契约）：图片输出按 0 且标记 Explicit，图片输入归零后回退文本输入价，
//     避免目录图片价泄漏进渠道自定义定价；
//   - InheritCatalogImagePrices=true：沿用目录图片价，目录也没有时分别回退文本价。
func applyChannelImagePriceOverrides(chPricing *ChannelModelPricing, pricing *ModelPricing) {
	if chPricing == nil || pricing == nil {
		return
	}
	if chPricing.ImageOutputPrice != nil {
		pricing.ImageOutputPricePerToken = *chPricing.ImageOutputPrice
		pricing.ImageOutputPriceExplicit = true
	} else if !chPricing.InheritCatalogImagePrices {
		pricing.ImageOutputPricePerToken = 0
		pricing.ImageOutputPriceExplicit = true
	}
	if chPricing.ImageInputPrice != nil {
		pricing.ImageInputPricePerToken = *chPricing.ImageInputPrice
	} else if !chPricing.InheritCatalogImagePrices {
		pricing.ImageInputPricePerToken = 0
	}
}

// applyRequestTierOverrides 应用按次/图片模式的渠道覆盖
func (r *ModelPricingResolver) applyRequestTierOverrides(chPricing *ChannelModelPricing, resolved *ResolvedPricing) {
	resolved.RequestTiers = filterValidIntervals(chPricing.Intervals)
	if chPricing.PerRequestPrice != nil {
		resolved.DefaultPerRequestPrice = *chPricing.PerRequestPrice
	}
}

// filterValidIntervals 过滤掉所有价格字段都为空的无效 interval。
// 前端可能创建了只有 min/max 但无价格的空 interval。
func filterValidIntervals(intervals []PricingInterval) []PricingInterval {
	var valid []PricingInterval
	for _, iv := range intervals {
		if iv.InputPrice != nil || iv.OutputPrice != nil ||
			iv.CacheWritePrice != nil || iv.CacheWrite1hPrice != nil || iv.CacheWrite12hPrice != nil || iv.CacheReadPrice != nil ||
			iv.PerRequestPrice != nil {
			valid = append(valid, iv)
		}
	}
	return valid
}

// GetIntervalPricing 根据 context token 数获取区间定价。
// 如果有区间列表，找到匹配区间并构造 ModelPricing；否则直接返回 BasePricing。
func (r *ModelPricingResolver) GetIntervalPricing(resolved *ResolvedPricing, totalContextTokens int) *ModelPricing {
	if len(resolved.Intervals) == 0 {
		return resolved.BasePricing
	}

	iv := FindMatchingInterval(resolved.Intervals, totalContextTokens)
	if iv == nil {
		return resolved.BasePricing
	}

	return intervalToModelPricing(iv, resolved.SupportsCacheBreakdown, resolved.channelPricing, resolved.BasePricing)
}

// intervalToModelPricing 将区间定价转换为 ModelPricing
func intervalToModelPricing(iv *PricingInterval, supportsCacheBreakdown bool, chPricing *ChannelModelPricing, base *ModelPricing) *ModelPricing {
	pricing := &ModelPricing{
		SupportsCacheBreakdown:     supportsCacheBreakdown,
		ApplyServiceTierMultiplier: true,
	}
	if iv.InputPrice != nil {
		pricing.InputPricePerToken = *iv.InputPrice
	}
	if iv.OutputPrice != nil {
		pricing.OutputPricePerToken = *iv.OutputPrice
	}
	if iv.CacheWritePrice != nil {
		pricing.CacheCreationPricePerToken = *iv.CacheWritePrice
		pricing.CacheCreationPriceExplicit = true
		pricing.CacheCreation5mPrice = *iv.CacheWritePrice
		pricing.CacheCreation1hPrice = *iv.CacheWritePrice
	}
	applyChannelCacheWriteTTLPrices(pricing, iv.CacheWritePrice, iv.CacheWrite1hPrice, iv.CacheWrite12hPrice)
	if iv.CacheReadPrice != nil {
		pricing.CacheReadPricePerToken = *iv.CacheReadPrice
	}
	// 渠道定价存在时，ImageOutputPrice 显式覆盖；图片输入价用渠道级配置
	// （区间不携带图片输入价，与 image_output 一致）。
	if chPricing != nil {
		if chPricing.InheritCatalogImagePrices && base != nil {
			pricing.ImageInputPricePerToken = base.ImageInputPricePerToken
			pricing.ImageOutputPricePerToken = base.ImageOutputPricePerToken
			pricing.ImageOutputPriceExplicit = base.ImageOutputPriceExplicit
		}
		applyChannelImagePriceOverrides(chPricing, pricing)
		applyChannelServiceTierMultipliers(pricing, chPricing.FastMultiplier, chPricing.FlexMultiplier, chPricing.UltrafastMultiplier)
		pricing.ReasoningEffortMultipliers = chPricing.ReasoningEffortMultipliers
	}
	return pricing
}

// GetRequestTierPrice 根据层级标签获取按次价格
func (r *ModelPricingResolver) GetRequestTierPrice(resolved *ResolvedPricing, tierLabel string) float64 {
	if resolved == nil {
		return 0
	}
	tierLabel = strings.TrimSpace(tierLabel)
	if tierLabel == "" {
		return 0
	}
	for _, tier := range resolved.RequestTiers {
		if tier.PerRequestPrice != nil && requestTierLabelMatches(tier.TierLabel, tierLabel) {
			return *tier.PerRequestPrice
		}
	}
	return 0
}

// requestTierLabelMatches accepts video resolution aliases while keeping all
// other tier labels case-insensitive and exact. Empty labels never match.
func requestTierLabelMatches(storedLabel, tierLabel string) bool {
	storedLabel = strings.TrimSpace(storedLabel)
	if storedLabel == "" {
		return false
	}
	if storedLabel == tierLabel {
		return true
	}
	if got, ok := ClassifyVideoBillingResolution(storedLabel); ok {
		if want, ok := ClassifyVideoBillingResolution(tierLabel); ok && got == want {
			return true
		}
	}
	return strings.EqualFold(storedLabel, tierLabel)
}

// GetRequestTierPriceByContext 根据 context token 数获取按次价格
func (r *ModelPricingResolver) GetRequestTierPriceByContext(resolved *ResolvedPricing, totalContextTokens int) float64 {
	iv := FindMatchingInterval(resolved.RequestTiers, totalContextTokens)
	if iv != nil && iv.PerRequestPrice != nil {
		return *iv.PerRequestPrice
	}
	return 0
}
