package service

import (
	"context"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

const (
	defaultInflightDefaultMaxTokens    = 8192
	inflightInputBytesPerTokenEstimate = 4
	inflightUnpricedLogInterval        = time.Minute
)

// InflightEstimateKind 是在途预留的估价口径。
type InflightEstimateKind int

const (
	// InflightEstimateToken 文本类：输入估算 + 输出上限（渠道按次定价时按次计）。
	InflightEstimateToken InflightEstimateKind = iota
	// InflightEstimateImage 图片生成：按张计，取各尺寸档最高单价。
	InflightEstimateImage
	// InflightEstimatePerRequest 按次类（独立搜索等）：只计按次价与搜索附加费。
	InflightEstimatePerRequest
	// InflightEstimateVideo 视频生成：按秒 × 条数。
	InflightEstimateVideo
)

// InflightEstimateRequest 是单请求估价输入。Model 为空表示非计量请求，不预留。
type InflightEstimateRequest struct {
	Model     string
	BodyBytes int
	MaxTokens int
	Kind      InflightEstimateKind
	// Units 是按次/按张数量（<=0 视为 1）。
	Units int
	// SearchCalls 是叠加的网页搜索次数（按分组 web_search_price_per_call 计）。
	SearchCalls          int
	VideoResolution      string
	VideoDurationSeconds int
}

// inflightEstimateDeps 是两种网关 service 共用的估价依赖；全部读内存缓存，不直接查库。
type inflightEstimateDeps struct {
	cfg            *config.Config
	billing        *BillingService
	resolver       *ModelPricingResolver
	resolveMapping func(ctx context.Context, groupID int64, model string) ChannelMappingResult
	userGroupRate  func(ctx context.Context, userID, groupID int64, groupDefault float64) float64
}

var inflightUnpricedLastLog atomic.Int64

func logInflightUnpriced(model string, groupID *int64) {
	now := time.Now().UnixNano()
	last := inflightUnpricedLastLog.Load()
	if now-last < int64(inflightUnpricedLogInterval) || !inflightUnpricedLastLog.CompareAndSwap(last, now) {
		return
	}
	var gid int64
	if groupID != nil {
		gid = *groupID
	}
	logger.LegacyPrintf("service.billing_cache", "Warning: inflight reservation cannot price model=%q group=%d (throttled log)", model, gid)
}

// inflightBillingModelCandidates 按计费路径的口径挑选候选计费模型：
// channel_mapped（默认）、upstream、response_model 取映射后模型与请求模型的较高者；
// requested 取请求模型，查无价时回退到映射后模型。
func inflightBillingModelCandidates(ctx context.Context, deps inflightEstimateDeps, apiKey *APIKey, model string) (primary, fallbacks []string) {
	primary = []string{model}
	if apiKey == nil || apiKey.GroupID == nil || deps.resolveMapping == nil {
		return primary, nil
	}
	m := deps.resolveMapping(ctx, *apiKey.GroupID, model)
	if mapped := strings.TrimSpace(m.MappedModel); mapped != "" && mapped != model {
		if m.BillingModelSource == BillingModelSourceRequested {
			fallbacks = []string{mapped}
		} else {
			primary = []string{mapped, model}
		}
	}
	return primary, fallbacks
}

func (d inflightEstimateDeps) rates(ctx context.Context, apiKey *APIKey) (text, image float64) {
	rate := 1.0
	if d.cfg != nil && d.cfg.Default.RateMultiplier > 0 {
		rate = d.cfg.Default.RateMultiplier
	}
	if apiKey != nil && apiKey.GroupID != nil && apiKey.Group != nil {
		rate = apiKey.Group.RateMultiplier
		if d.userGroupRate != nil && apiKey.User != nil {
			rate = d.userGroupRate(ctx, apiKey.User.ID, *apiKey.GroupID, rate)
		}
	}
	return computePeakAwareMultipliers(apiKey, rate, timezone.Now())
}

func inflightTokenCounts(cfg config.InflightReservationConfig, bodyBytes, maxTokens int) (input, output int) {
	if bodyBytes > 0 {
		input = bodyBytes / inflightInputBytesPerTokenEstimate
	}
	if cfg.MaxInputTokens > 0 && input > cfg.MaxInputTokens {
		input = cfg.MaxInputTokens
	}
	output = maxTokens
	if output <= 0 {
		output = cfg.DefaultMaxTokens
		if output <= 0 {
			output = defaultInflightDefaultMaxTokens
		}
	}
	if cfg.MaxOutputTokens > 0 && output > cfg.MaxOutputTokens {
		output = cfg.MaxOutputTokens
	}
	return input, output
}

func inflightMaxPerRequestPrice(resolved *ResolvedPricing) float64 {
	if resolved == nil {
		return 0
	}
	p := resolved.DefaultPerRequestPrice
	for _, tier := range resolved.RequestTiers {
		if tier.PerRequestPrice != nil && *tier.PerRequestPrice > p {
			p = *tier.PerRequestPrice
		}
	}
	return p
}

func inflightValidCost(v float64) bool { return v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0) }

func (d inflightEstimateDeps) estimateOne(ctx context.Context, apiKey *APIKey, model string, req InflightEstimateRequest, textRate, imageRate float64) float64 {
	units := req.Units
	if units <= 0 {
		units = 1
	}
	var resolved *ResolvedPricing
	if d.resolver != nil {
		in := PricingInput{Model: model}
		if apiKey != nil {
			in.GroupID = apiKey.GroupID
			in.Group = apiKey.Group
		}
		resolved = d.resolver.Resolve(ctx, in)
	}

	tokenCost := func() float64 {
		var cfg config.InflightReservationConfig
		if d.cfg != nil {
			cfg = d.cfg.Billing.InflightReservation
		}
		inputTokens, outputTokens := inflightTokenCounts(cfg, req.BodyBytes, req.MaxTokens)
		var pricing *ModelPricing
		if resolved != nil && (resolved.Mode == BillingModeToken || resolved.Mode == "") {
			pricing = d.resolver.GetIntervalPricing(resolved, inputTokens)
		}
		if pricing == nil && d.billing != nil {
			pricing, _ = d.billing.GetModelPricing(model)
		}
		if pricing == nil {
			return 0
		}
		return (float64(inputTokens)*pricing.InputPricePerToken + float64(outputTokens)*pricing.OutputPricePerToken) * textRate
	}

	var cost float64
	perRequestMode := resolved != nil && (resolved.Mode == BillingModePerRequest || resolved.Mode == BillingModeImage || resolved.Mode == BillingModeVideo)
	mediaRate := math.Max(textRate, imageRate)
	switch req.Kind {
	case InflightEstimateImage:
		if perRequestMode {
			cost = inflightMaxPerRequestPrice(resolved) * float64(units) * imageRate
		}
		if d.billing != nil {
			groupPrices := imagePriceConfigFromAPIKey(apiKey)
			for _, tier := range []string{ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K} {
				if b := d.billing.CalculateImageCost(model, tier, units, groupPrices, imageRate); b != nil && b.ActualCost > cost {
					cost = b.ActualCost
				}
			}
		}
		if cost <= 0 {
			cost = tokenCost()
		}
	case InflightEstimateVideo:
		if perRequestMode {
			cost = inflightMaxPerRequestPrice(resolved) * float64(units) * mediaRate
		}
		if d.billing != nil {
			if b, err := d.billing.CalculateVideoCost(model, req.VideoResolution, units, req.VideoDurationSeconds, videoPriceConfigFromAPIKey(apiKey), mediaRate); err == nil && b != nil && b.ActualCost > cost {
				cost = b.ActualCost
			}
		}
	default:
		if perRequestMode {
			rate := textRate
			if resolved.Mode == BillingModeImage {
				rate = imageRate
			}
			cost = inflightMaxPerRequestPrice(resolved) * float64(units) * rate
		} else if req.Kind != InflightEstimatePerRequest {
			cost = tokenCost()
		}
	}
	if req.SearchCalls > 0 && d.billing != nil {
		if b := d.billing.CalculateWebSearchCost(req.SearchCalls, webSearchPricePerCallFromAPIKey(apiKey), textRate); b != nil && b.ActualCost > 0 {
			cost += b.ActualCost
		}
	}
	if !inflightValidCost(cost) {
		return 0
	}
	return cost
}

// estimate 返回保守的单请求费用（USD，已乘倍率）。
// (0,true) 表示无需预留（非计量请求或免费分组）；(0,false) 表示无法定价。
func (d inflightEstimateDeps) estimate(ctx context.Context, apiKey *APIKey, req InflightEstimateRequest) (float64, bool) {
	if apiKey == nil || apiKey.User == nil {
		return 0, false
	}
	if req.Model == "" {
		return 0, true
	}
	textRate, imageRate := d.rates(ctx, apiKey)
	if textRate <= 0 && imageRate <= 0 {
		return 0, true
	}
	primary, fallbacks := inflightBillingModelCandidates(ctx, d, apiKey, req.Model)
	best := 0.0
	for _, m := range primary {
		if c := d.estimateOne(ctx, apiKey, m, req, textRate, imageRate); c > best {
			best = c
		}
	}
	// composite 分组的别名可能命中家族模糊价，与渠道映射后的具体模型一起取最高。
	if best <= 0 || (apiKey.Group != nil && apiKey.Group.Platform == PlatformComposite) {
		for _, m := range fallbacks {
			if c := d.estimateOne(ctx, apiKey, m, req, textRate, imageRate); c > best {
				best = c
			}
		}
	}
	if best <= 0 {
		logInflightUnpriced(req.Model, apiKey.GroupID)
		return 0, false
	}
	return best, true
}

// EstimateInflightReservation 按计费路径的口径（计费模型、定价解析器、倍率）估算在途预留金额。
// 第二个返回值为 false 表示无法定价。
func (s *GatewayService) EstimateInflightReservation(ctx context.Context, apiKey *APIKey, req InflightEstimateRequest) (float64, bool) {
	if s == nil {
		return 0, false
	}
	d := inflightEstimateDeps{cfg: s.cfg, billing: s.billingService, resolver: s.resolver, userGroupRate: s.getUserGroupRateMultiplier}
	if s.channelService != nil {
		d.resolveMapping = s.channelService.ResolveChannelMapping
	}
	return d.estimate(ctx, apiKey, req)
}

// EstimateInflightReservation 同 GatewayService.EstimateInflightReservation，使用 OpenAI 网关的倍率口径。
func (s *OpenAIGatewayService) EstimateInflightReservation(ctx context.Context, apiKey *APIKey, req InflightEstimateRequest) (float64, bool) {
	if s == nil {
		return 0, false
	}
	d := inflightEstimateDeps{cfg: s.cfg, billing: s.billingService, resolver: s.resolver, userGroupRate: s.ResolveUserGroupRateMultiplier}
	if s.channelService != nil {
		d.resolveMapping = s.channelService.ResolveChannelMapping
	}
	return d.estimate(ctx, apiKey, req)
}
