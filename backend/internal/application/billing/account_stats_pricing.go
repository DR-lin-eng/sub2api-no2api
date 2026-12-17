package billing

import (
	"context"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

type AccountStatsChannelReader interface {
	GetChannelForGroup(context.Context, int64) (*domain.Channel, error)
	GetGroupPlatform(context.Context, int64) string
}

// resolveAccountStatsCostScaled 计算账号统计定价费用。
// 返回 nil 表示不覆盖，使用默认公式（total_cost × account_rate_multiplier）。
//
// 优先级（先命中为准）：
//  1. 自定义规则（始终尝试，不依赖 ApplyPricingToAccountStats 开关）
//  2. ApplyPricingToAccountStats 启用时，直接使用本次请求的客户计费（倍率前的 totalCost）
//  3. 模型定价文件（LiteLLM）中上游模型的默认价格
//  4. nil → 走默认公式（total_cost × account_rate_multiplier）
//
// upstreamModel 是最终发往上游的模型 ID。
// totalCost 是本次请求的客户计费（倍率前），用于优先级 2。
// serviceTier 是最终参与用户计费的 OpenAI 服务层级，用于优先级 3。
// pricingAt 与本次客户计费使用同一时刻，避免跨峰谷请求的成本与售价错位。
// upstreamPriceFactor is the upstream endpoint price multiplier (see
// ForwardResult.UpstreamPriceMultiplier); it only scales priority 3.
func ResolveAccountStatsCostScaled(
	ctx context.Context,
	upstreamPriceFactor float64,
	channelService AccountStatsChannelReader,
	billingService AccountStatsBillingEngine,
	accountID int64,
	groupID int64,
	upstreamModel string,
	tokens domain.UsageTokens,
	requestCount int,
	totalCost float64,
	serviceTier string,
	pricingAt time.Time,
	longContextBillingEnabled ...bool,
) *float64 {
	channelService = nilcontract.Normalize(channelService)
	if channelService == nil || upstreamModel == "" {
		return nil
	}
	channel, err := channelService.GetChannelForGroup(ctx, groupID)
	if err != nil || channel == nil {
		return nil
	}

	platform := channelService.GetGroupPlatform(ctx, groupID)

	// 优先级 1：自定义规则（始终尝试）
	if cost := tryCustomRules(channel, accountID, groupID, platform, upstreamModel, tokens, requestCount); cost != nil {
		return cost
	}

	// 优先级 2：渠道开启"应用模型定价到账号统计"时，直接使用客户计费（倍率前）
	if channel.ApplyPricingToAccountStats {
		cost := totalCost
		if cost <= 0 {
			return nil
		}
		return &cost
	}

	// 优先级 3：模型定价文件（LiteLLM）默认价格
	billingService = nilcontract.Normalize(billingService)
	if billingService != nil {
		cost := tryModelFilePricing(billingService, upstreamModel, tokens, serviceTier, pricingAt, longContextBillingEnabled...)
		if cost != nil && upstreamPriceFactor > 0 {
			*cost *= upstreamPriceFactor
		}
		return cost
	}

	return nil
}

// tryModelFilePricing 使用模型定价文件（LiteLLM/fallback）中的价格计算费用。
// Reuse the same pricing pipeline as user billing so image-token subsets,
// cache TTLs, service tiers and model policies cannot drift here.
func tryModelFilePricing(billingService AccountStatsBillingEngine, model string, tokens domain.UsageTokens, serviceTier string, pricingAt time.Time, longContextBillingEnabled ...bool) *float64 {
	enabled := true
	if len(longContextBillingEnabled) > 0 {
		enabled = longContextBillingEnabled[0]
	}
	breakdown, err := billingService.CalculateCostUnified(CostInput{
		Model: model, Tokens: tokens, RateMultiplier: 1,
		ServiceTier: NormalizeBillingServiceTier(serviceTier), LongContextBillingEnabled: &enabled,
		PricingAt: pricingAt,
	})
	if err != nil || breakdown == nil || breakdown.TotalCost <= 0 {
		return nil
	}
	return &breakdown.TotalCost
}

// tryCustomRules 遍历自定义规则，按数组顺序先命中为准。
func tryCustomRules(
	channel *domain.Channel, accountID, groupID int64,
	platform, model string, tokens domain.UsageTokens, requestCount int,
) *float64 {
	modelLower := strings.ToLower(model)
	for _, rule := range channel.AccountStatsPricingRules {
		if !matchAccountStatsRule(&rule, accountID, groupID) {
			continue
		}
		pricing := findPricingForModel(rule.Pricing, platform, modelLower)
		if pricing == nil {
			continue // 规则匹配但模型不在规则定价中，继续下一条
		}
		return calculateStatsCost(pricing, tokens, requestCount)
	}
	return nil
}

// matchAccountStatsRule 检查规则是否匹配指定的 accountID 和 groupID。
// 匹配条件：accountID ∈ rule.AccountIDs 或 groupID ∈ rule.GroupIDs。
// 如果规则的 AccountIDs 和 GroupIDs 都为空，视为不匹配。
func matchAccountStatsRule(rule *domain.AccountStatsPricingRule, accountID, groupID int64) bool {
	if len(rule.AccountIDs) == 0 && len(rule.GroupIDs) == 0 {
		return false
	}
	for _, id := range rule.AccountIDs {
		if id == accountID {
			return true
		}
	}
	for _, id := range rule.GroupIDs {
		if id == groupID {
			return true
		}
	}
	return false
}

// findPricingForModel 在定价列表中查找匹配的模型定价。
// 先精确匹配，再通配符匹配（按配置顺序，先匹配先使用）。
func findPricingForModel(pricingList []domain.ChannelModelPricing, platform, modelLower string) *domain.ChannelModelPricing {
	// 精确匹配优先
	for i := range pricingList {
		p := &pricingList[i]
		if !isPlatformMatch(platform, p.Platform) {
			continue
		}
		for _, m := range p.Models {
			if strings.ToLower(m) == modelLower {
				return p
			}
		}
	}
	// 通配符匹配：按配置顺序，先匹配先使用
	for i := range pricingList {
		p := &pricingList[i]
		if !isPlatformMatch(platform, p.Platform) {
			continue
		}
		for _, m := range p.Models {
			ml := strings.ToLower(m)
			if !strings.HasSuffix(ml, "*") {
				continue
			}
			prefix := strings.TrimSuffix(ml, "*")
			if strings.HasPrefix(modelLower, prefix) {
				return p
			}
		}
	}
	return nil
}

// isPlatformMatch 判断平台是否匹配（空平台视为不限平台）。
func isPlatformMatch(queryPlatform, pricingPlatform string) bool {
	if queryPlatform == "" || pricingPlatform == "" {
		return true
	}
	return queryPlatform == pricingPlatform
}

// calculateStatsCost 使用给定的定价计算费用（不含任何倍率，原始费用）。
func calculateStatsCost(pricing *domain.ChannelModelPricing, tokens domain.UsageTokens, requestCount int) *float64 {
	if pricing == nil {
		return nil
	}
	switch pricing.BillingMode {
	case domain.BillingModePerRequest, domain.BillingModeImage:
		return calculatePerRequestStatsCost(pricing, requestCount)
	default:
		return calculateTokenStatsCost(pricing, tokens)
	}
}

// calculatePerRequestStatsCost 按次/图片计费。
func calculatePerRequestStatsCost(pricing *domain.ChannelModelPricing, requestCount int) *float64 {
	if pricing.PerRequestPrice == nil || *pricing.PerRequestPrice <= 0 {
		return nil
	}
	cost := *pricing.PerRequestPrice * float64(requestCount)
	return &cost
}

// calculateTokenStatsCost Token 计费。
// If the pricing has intervals, find the matching interval by total token count
// and use its prices instead of the flat pricing fields.
func calculateTokenStatsCost(pricing *domain.ChannelModelPricing, tokens domain.UsageTokens) *float64 {
	p := pricing
	if len(pricing.Intervals) > 0 {
		totalTokens := tokens.InputTokens + tokens.OutputTokens + tokens.CacheCreationTokens + tokens.CacheReadTokens
		if iv := domain.FindMatchingInterval(pricing.Intervals, totalTokens); iv != nil {
			p = &domain.ChannelModelPricing{
				InputPrice:         iv.InputPrice,
				OutputPrice:        iv.OutputPrice,
				CacheWritePrice:    iv.CacheWritePrice,
				CacheWrite1hPrice:  iv.CacheWrite1hPrice,
				CacheWrite12hPrice: iv.CacheWrite12hPrice,
				CacheReadPrice:     iv.CacheReadPrice,
				PerRequestPrice:    iv.PerRequestPrice,
			}
		}
	}
	deref := func(ptr *float64) float64 {
		if ptr == nil {
			return 0
		}
		return *ptr
	}
	cost := float64(tokens.InputTokens)*deref(p.InputPrice) +
		float64(tokens.OutputTokens)*deref(p.OutputPrice) +
		accountStatsCacheWriteCost(tokens, p) +
		float64(tokens.CacheReadTokens)*deref(p.CacheReadPrice) +
		float64(tokens.ImageOutputTokens)*deref(p.ImageOutputPrice)
	if cost <= 0 {
		return nil
	}
	return &cost
}

// applyAccountStatsCost resolves the account stats cost for a usage log entry.
// It resolves the upstream model (falling back to the requested model) and calls
// the 4-level priority chain via resolveAccountStatsCost.
func ApplyAccountStatsCost(
	ctx context.Context,
	usageLog *domain.UsageLog,
	cs AccountStatsChannelReader, bs AccountStatsBillingEngine,
	accountID int64, groupID int64,
	upstreamModel, requestedModel string,
	tokens domain.UsageTokens,
	totalCost float64,
	pricingAt time.Time,
	longContextBillingEnabled ...bool,
) {
	ApplyAccountStatsCostScaled(ctx, 1, usageLog, cs, bs, accountID, groupID, upstreamModel, requestedModel,
		tokens, totalCost, pricingAt, longContextBillingEnabled...)
}

// applyAccountStatsCostScaled is applyAccountStatsCost with the upstream
// endpoint price multiplier.
func ApplyAccountStatsCostScaled(
	ctx context.Context,
	upstreamPriceFactor float64,
	usageLog *domain.UsageLog,
	cs AccountStatsChannelReader, bs AccountStatsBillingEngine,
	accountID int64, groupID int64,
	upstreamModel, requestedModel string,
	tokens domain.UsageTokens,
	totalCost float64,
	pricingAt time.Time,
	longContextBillingEnabled ...bool,
) {
	model := upstreamModel
	if model == "" {
		model = requestedModel
	}
	requestCount := 1
	if usageLog != nil && usageLog.ImageCount > 0 {
		requestCount = usageLog.ImageCount
	}
	serviceTier := ""
	if usageLog != nil && usageLog.ServiceTier != nil {
		serviceTier = *usageLog.ServiceTier
	}
	usageLog.AccountStatsCost = ResolveAccountStatsCostScaled(
		ctx, upstreamPriceFactor, cs, bs, accountID, groupID, model, tokens, requestCount, totalCost, serviceTier, pricingAt, longContextBillingEnabled...,
	)
}

func accountStatsCacheWriteCost(tokens domain.UsageTokens, p *domain.ChannelModelPricing) float64 {
	base := 0.0
	if p.CacheWritePrice != nil {
		base = *p.CacheWritePrice
	}
	if p.CacheWrite12hPrice != nil && tokens.CacheCreation12hTokens > 0 &&
		tokens.CacheCreation30mTokens >= 0 && tokens.CacheCreation30mTokens+tokens.CacheCreation12hTokens == tokens.CacheCreationTokens {
		return float64(tokens.CacheCreation30mTokens)*base + float64(tokens.CacheCreation12hTokens)**p.CacheWrite12hPrice
	}
	if p.CacheWrite1hPrice != nil && tokens.CacheCreation1hTokens > 0 {
		oneHour := min(tokens.CacheCreation1hTokens, tokens.CacheCreationTokens)
		return float64(tokens.CacheCreationTokens-oneHour)*base + float64(oneHour)**p.CacheWrite1hPrice
	}
	return float64(tokens.CacheCreationTokens) * base
}

// ApplyAccountStatsCostWithTurns evaluates token intervals per model turn.
// A fixed price and the option to reuse customer total both apply only once.
func ApplyAccountStatsCostWithTurns(ctx context.Context, turns []domain.OpenAITurnUsage, log *domain.UsageLog, cs AccountStatsChannelReader, bs AccountStatsBillingEngine, accountID, groupID int64, model, requested string, tokens domain.UsageTokens, total float64, at time.Time, longEnabled bool) {
	if len(turns) == 0 {
		ApplyAccountStatsCost(ctx, log, cs, bs, accountID, groupID, model, requested, tokens, total, at, longEnabled)
		return
	}
	if model == "" {
		model = requested
	}
	if nilcontract.Normalize(cs) == nil || model == "" || log == nil {
		return
	}
	ch, err := cs.GetChannelForGroup(ctx, groupID)
	if err != nil || ch == nil {
		return
	}
	platform := cs.GetGroupPlatform(ctx, groupID)
	var sum float64
	for _, rule := range ch.AccountStatsPricingRules {
		if !matchAccountStatsRule(&rule, accountID, groupID) {
			continue
		}
		price := findPricingForModel(rule.Pricing, platform, strings.ToLower(model))
		if price == nil {
			continue
		}
		if price.BillingMode == domain.BillingModePerRequest || price.BillingMode == domain.BillingModeVideo || price.BillingMode == domain.BillingModeImage {
			if cost := calculatePerRequestStatsCost(price, 1); cost != nil {
				sum = *cost
			}
		} else {
			for _, turn := range turns {
				if cost := calculateTokenStatsCost(price, turn.BillingUsageTokens()); cost != nil {
					sum += *cost
				}
			}
		}
		if sum > 0 {
			if log.ReasoningEffort != nil {
				sum *= domain.ReasoningEffortBillingMultiplier(*log.ReasoningEffort, price.ReasoningEffortMultipliers)
			}
			log.AccountStatsCost = &sum
			return
		}
		break
	}
	if ch.ApplyPricingToAccountStats {
		sum = total
	} else if nilcontract.Normalize(bs) != nil {
		for _, turn := range turns {
			tier := ""
			if turn.ServiceTier != nil {
				tier = *turn.ServiceTier
			}
			if cost := tryModelFilePricing(bs, model, turn.BillingUsageTokens(), tier, at, longEnabled); cost != nil {
				sum += *cost
			}
		}
	}
	if sum > 0 {
		log.AccountStatsCost = &sum
	}
}
