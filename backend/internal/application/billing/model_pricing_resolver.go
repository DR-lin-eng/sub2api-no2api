package billing

import (
	"context"
	"log/slog"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

// PricingSource 定价来源标识
const (
	PricingSourceGroup    = "group"
	PricingSourceChannel  = "channel"
	PricingSourceLiteLLM  = "litellm"
	PricingSourceFallback = "fallback"
)

// ModelPricingResolver 统一模型定价解析器。
// 解析链：Group → Channel → LiteLLM → Fallback。
type ChannelModelPricingReader interface {
	GetChannelModelPricing(context.Context, int64, string) *domain.ChannelModelPricing
}

type ModelPricingResolver struct {
	channelService ChannelModelPricingReader
	billingService *BillingService
}

// NewModelPricingResolver 创建定价解析器实例
func NewModelPricingResolver(channelService ChannelModelPricingReader, billingService *BillingService) *ModelPricingResolver {
	return &ModelPricingResolver{
		channelService: nilcontract.Normalize(channelService),
		billingService: billingService,
	}
}

func (r *ModelPricingResolver) ChannelPricingReader() ChannelModelPricingReader {
	return r.channelService
}

// BillingEngine returns the same pricing engine used by this resolver.
func (r *ModelPricingResolver) BillingEngine() *BillingService {
	return r.billingService
}

// Resolve 解析模型定价。
// 1. 获取基础定价（LiteLLM → Fallback）
// 2. 如果指定了 GroupID，查找渠道定价并覆盖
func (r *ModelPricingResolver) Resolve(ctx context.Context, input domain.PricingInput) *domain.ResolvedPricing {
	groupPricing := input.Group.ModelPricingFor(input.Model)
	if groupPricing != nil {
		mode := groupPricing.BillingMode
		if mode == "" {
			mode = domain.BillingModeToken
		}
		if mode != domain.BillingModeToken {
			resolved := r.resolveConfiguredPricing(groupPricing, input.Model, PricingSourceGroup)
			resolved.LongContextPricingDisabled = input.Group != nil && !input.Group.LongContextPricingEnabled
			resolved.DeepSeekPeakPricingDisabled = input.Group != nil && !input.Group.DeepSeekPeakPricingEnabled
			return resolved
		}
	}

	var chPricing *domain.ChannelModelPricing
	if input.GroupID != nil && r.channelService != nil {
		chPricing = r.channelService.GetChannelModelPricing(ctx, *input.GroupID, input.Model)
		if chPricing != nil && groupPricing == nil {
			mode := chPricing.BillingMode
			if mode == "" {
				mode = domain.BillingModeToken
			}
			if mode == domain.BillingModePerRequest || mode == domain.BillingModeImage || mode == domain.BillingModeVideo {
				resolved := &domain.ResolvedPricing{
					Mode:           mode,
					Source:         PricingSourceChannel,
					ChannelPricing: chPricing,
				}
				r.applyRequestTierOverrides(chPricing, resolved)
				return resolved
			}
		}
	}

	// 1. 获取基础定价
	basePricing, source := r.resolveBasePricing(input.Model)

	resolved := &domain.ResolvedPricing{
		Mode:                   domain.BillingModeToken,
		BasePricing:            basePricing,
		Source:                 source,
		SupportsCacheBreakdown: basePricing != nil && basePricing.SupportsCacheBreakdown,
	}
	resolved.LongContextPricingDisabled = input.Group != nil && !input.Group.LongContextPricingEnabled
	resolved.DeepSeekPeakPricingDisabled = input.Group != nil && !input.Group.DeepSeekPeakPricingEnabled

	// 2. 如果有渠道定价，应用覆盖。chPricing 已在函数入口查询，
	// 不再对无渠道定价的常规请求重复读取同一缓存。
	if chPricing != nil && (chPricing.BillingMode == "" || chPricing.BillingMode == domain.BillingModeToken) {
		resolved.Source = PricingSourceChannel
		resolved.ChannelPricing = chPricing
		r.applyTokenOverrides(chPricing, resolved)
	}
	if groupPricing != nil {
		// A group token card replaces the base tier while retaining any higher
		// channel tiers and the built-in long-context metadata.
		dropChannelBaseTier(resolved)
		resolved.Source = PricingSourceGroup
		resolved.ChannelPricing = groupPricing
		r.applyTokenOverrides(groupPricing, resolved)
	}
	if resolved.LongContextPricingDisabled && len(resolved.Intervals) > 0 {
		if groupPricing != nil {
			resolved.Intervals = nil
		} else {
			r.applyFirstTokenTier(resolved, chPricing)
		}
	}

	return resolved
}

func (r *ModelPricingResolver) resolveConfiguredPricing(config *domain.ChannelModelPricing, model, source string) *domain.ResolvedPricing {
	mode := config.BillingMode
	if mode == "" {
		mode = domain.BillingModeToken
	}
	resolved := &domain.ResolvedPricing{Mode: mode, Source: source, ChannelPricing: config}
	if mode == domain.BillingModePerRequest || mode == domain.BillingModeImage || mode == domain.BillingModeVideo {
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
func dropChannelBaseTier(resolved *domain.ResolvedPricing) {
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

func (r *ModelPricingResolver) applyFirstTokenTier(resolved *domain.ResolvedPricing, config *domain.ChannelModelPricing) {
	if resolved == nil || config == nil || len(resolved.Intervals) == 0 {
		return
	}
	first := resolved.Intervals[0]
	for i := 1; i < len(resolved.Intervals); i++ {
		if resolved.Intervals[i].MinTokens < first.MinTokens {
			first = resolved.Intervals[i]
		}
	}
	resolved.BasePricing = IntervalToModelPricing(&first, resolved.SupportsCacheBreakdown, config, resolved.BasePricing)
	resolved.Intervals = nil
}

// resolveBasePricing 从 LiteLLM 或 Fallback 获取基础定价
func (r *ModelPricingResolver) resolveBasePricing(model string) (*domain.ModelPricing, string) {
	pricing, err := r.billingService.GetModelPricing(model)
	if err != nil {
		slog.Debug("failed to get model pricing from LiteLLM, using fallback",
			"model", model, "error", err)
		return nil, PricingSourceFallback
	}
	return pricing, PricingSourceLiteLLM
}

// applyTokenOverrides 应用 token 模式的渠道覆盖
func (r *ModelPricingResolver) applyTokenOverrides(chPricing *domain.ChannelModelPricing, resolved *domain.ResolvedPricing) {
	// 过滤掉所有价格字段都为空的无效 interval
	validIntervals := filterValidIntervals(chPricing.Intervals)

	// Matching intervals have priority; outside them the explicit flat channel/group prices still apply.
	if len(validIntervals) > 0 {
		resolved.Intervals = validIntervals
	}
	if resolved.BasePricing == nil {
		resolved.BasePricing = &domain.ModelPricing{}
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
	ApplyChannelCacheWriteTTLPrices(resolved.BasePricing, chPricing.CacheWritePrice, chPricing.CacheWrite1hPrice, chPricing.CacheWrite12hPrice)
	ApplyChannelServiceTierMultipliers(resolved.BasePricing, chPricing.FastMultiplier, chPricing.FlexMultiplier, chPricing.UltrafastMultiplier)
	resolved.BasePricing.ReasoningEffortMultipliers = chPricing.ReasoningEffortMultipliers
	if chPricing.CacheReadPrice != nil {
		resolved.BasePricing.CacheReadPricePerToken = *chPricing.CacheReadPrice
	}
	ApplyChannelImagePriceOverrides(chPricing, resolved.BasePricing)
}

// applyChannelImagePriceOverrides 应用渠道图片输入/输出价。渠道填写（含 0）时覆盖目录价，
// 图片输出同时标记 Explicit（显式 0 即免费）。留空时：
//   - 默认（旧契约）：图片输出按 0 且标记 Explicit，图片输入归零后回退文本输入价，
//     避免目录图片价泄漏进渠道自定义定价；
//   - InheritCatalogImagePrices=true：沿用目录图片价，目录也没有时分别回退文本价。
func ApplyChannelImagePriceOverrides(chPricing *domain.ChannelModelPricing, pricing *domain.ModelPricing) {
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
func (r *ModelPricingResolver) applyRequestTierOverrides(chPricing *domain.ChannelModelPricing, resolved *domain.ResolvedPricing) {
	resolved.RequestTiers = filterValidIntervals(chPricing.Intervals)
	if chPricing.PerRequestPrice != nil {
		resolved.DefaultPerRequestPrice = *chPricing.PerRequestPrice
	}
}

// filterValidIntervals 过滤掉所有价格字段都为空的无效 interval。
// 前端可能创建了只有 min/max 但无价格的空 interval。
func filterValidIntervals(intervals []domain.PricingInterval) []domain.PricingInterval {
	var valid []domain.PricingInterval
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
func (r *ModelPricingResolver) GetIntervalPricing(resolved *domain.ResolvedPricing, totalContextTokens int) *domain.ModelPricing {
	if len(resolved.Intervals) == 0 {
		return resolved.BasePricing
	}

	iv := domain.FindMatchingInterval(resolved.Intervals, totalContextTokens)
	if iv == nil {
		return resolved.BasePricing
	}

	return IntervalToModelPricing(iv, resolved.SupportsCacheBreakdown, resolved.ChannelPricing, resolved.BasePricing)
}

// intervalToModelPricing 将区间定价转换为 ModelPricing
func IntervalToModelPricing(iv *domain.PricingInterval, supportsCacheBreakdown bool, chPricing *domain.ChannelModelPricing, base *domain.ModelPricing) *domain.ModelPricing {
	pricing := &domain.ModelPricing{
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
	ApplyChannelCacheWriteTTLPrices(pricing, iv.CacheWritePrice, iv.CacheWrite1hPrice, iv.CacheWrite12hPrice)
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
		ApplyChannelImagePriceOverrides(chPricing, pricing)
		ApplyChannelServiceTierMultipliers(pricing, chPricing.FastMultiplier, chPricing.FlexMultiplier, chPricing.UltrafastMultiplier)
		pricing.ReasoningEffortMultipliers = chPricing.ReasoningEffortMultipliers
	}
	return pricing
}

// GetRequestTierPrice 根据层级标签获取按次价格
func (r *ModelPricingResolver) GetRequestTierPrice(resolved *domain.ResolvedPricing, tierLabel string) float64 {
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
	if got, ok := domain.ClassifyVideoBillingResolution(storedLabel); ok {
		if want, ok := domain.ClassifyVideoBillingResolution(tierLabel); ok && got == want {
			return true
		}
	}
	return strings.EqualFold(storedLabel, tierLabel)
}

// GetRequestTierPriceByContext 根据 context token 数获取按次价格
func (r *ModelPricingResolver) GetRequestTierPriceByContext(resolved *domain.ResolvedPricing, totalContextTokens int) float64 {
	iv := domain.FindMatchingInterval(resolved.RequestTiers, totalContextTokens)
	if iv != nil && iv.PerRequestPrice != nil {
		return *iv.PerRequestPrice
	}
	return 0
}
