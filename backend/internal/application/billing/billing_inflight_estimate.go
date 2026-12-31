package billing

import (
	"context"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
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
	InflightEstimateGrokVoice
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
	VoiceUnits           float64
	VideoResolution      string
	VideoDurationSeconds int
	Turns                int
	ExtraTurnBodyBytes   int
	ServiceTier          string
	ReasoningEffort      string
}

// inflightEstimateDeps 是两种网关 service 共用的估价依赖；全部读内存缓存，不直接查库。
type InflightEstimateDeps struct {
	Cfg            *config.Config                                                                 `json:"-" yaml:"-"`
	Billing        InflightBillingEngine                                                          `json:"-" yaml:"-"`
	Resolver       InflightPricingResolver                                                        `json:"-" yaml:"-"`
	ResolveMapping func(ctx context.Context, groupID int64, model string) ChannelMappingResult    `json:"-" yaml:"-"`
	UserGroupRate  func(ctx context.Context, userID, groupID int64, groupDefault float64) float64 `json:"-" yaml:"-"`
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
func inflightBillingModelCandidates(ctx context.Context, deps InflightEstimateDeps, apiKey *domain.APIKey, model string) (primary, fallbacks []string) {
	primary = []string{model}
	if apiKey == nil || apiKey.GroupID == nil || deps.ResolveMapping == nil {
		return primary, nil
	}
	m := deps.ResolveMapping(ctx, *apiKey.GroupID, model)
	if mapped := strings.TrimSpace(m.MappedModel); mapped != "" && mapped != model {
		if m.BillingModelSource == domain.BillingModelSourceRequested {
			fallbacks = []string{mapped}
		} else {
			primary = []string{mapped, model}
		}
	}
	return primary, fallbacks
}

func (d InflightEstimateDeps) rates(ctx context.Context, apiKey *domain.APIKey, pricingAt time.Time) (text, image float64) {
	rate := 1.0
	if d.Cfg != nil && d.Cfg.Default.RateMultiplier > 0 {
		rate = d.Cfg.Default.RateMultiplier
	}
	if apiKey != nil && apiKey.GroupID != nil && apiKey.Group != nil {
		rate = apiKey.Group.RateMultiplier
		if apiKey.User != nil {
			rate = RateForKey(ctx, apiKey, apiKey.User.ID, *apiKey.GroupID, rate, d.UserGroupRate)
		}
	}
	return domain.ComputePeakAwareMultipliers(apiKey, rate, pricingAt)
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

func inflightMaxPerRequestPrice(resolved *domain.ResolvedPricing) float64 {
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

func (d InflightEstimateDeps) estimateOne(ctx context.Context, apiKey *domain.APIKey, model string, req InflightEstimateRequest, textRate, imageRate float64, pricingAt time.Time) float64 {
	units := req.Units
	if units <= 0 {
		units = 1
	}
	var resolved *domain.ResolvedPricing
	if d.Resolver != nil {
		in := domain.PricingInput{Model: model}
		if apiKey != nil {
			in.GroupID = apiKey.GroupID
			in.Group = apiKey.Group
		}
		resolved = d.Resolver.Resolve(ctx, in)
	}

	tokenCost := func() float64 {
		var cfg config.InflightReservationConfig
		if d.Cfg != nil {
			cfg = d.Cfg.Billing.InflightReservation
		}
		inputTokens, outputTokens := inflightTokenCounts(cfg, req.BodyBytes, req.MaxTokens)
		if req.Turns > 1 || req.ExtraTurnBodyBytes > 0 {
			return d.estimateTurns(ctx, apiKey, model, req, resolved, inputTokens, outputTokens, textRate, pricingAt)
		}
		var pricing *domain.ModelPricing
		if resolved != nil && (resolved.Mode == domain.BillingModeToken || resolved.Mode == "") {
			pricing = d.Resolver.GetIntervalPricing(resolved, inputTokens)
		}
		if pricing == nil && d.Billing != nil {
			pricing, _ = d.Billing.GetModelPricing(model)
		}
		if pricing == nil {
			return 0
		}
		return (float64(inputTokens)*pricing.InputPricePerToken + float64(outputTokens)*pricing.OutputPricePerToken) * textRate * resolvedChannelTimeMultiplier(resolved, pricingAt)
	}

	var cost float64
	perRequestMode := resolved != nil && (resolved.Mode == domain.BillingModePerRequest || resolved.Mode == domain.BillingModeImage || resolved.Mode == domain.BillingModeVideo)
	mediaRate := math.Max(textRate, imageRate)
	switch req.Kind {
	case InflightEstimateGrokVoice:
		price := GrokVoiceUnitPrice(req.Model)
		if resolved != nil && resolved.Mode == domain.BillingModePerRequest && (resolved.Source == PricingSourceGroup || resolved.Source == PricingSourceChannel) {
			price = inflightMaxPerRequestPrice(resolved)
		}
		cost = price * req.VoiceUnits * textRate
	case InflightEstimateImage:
		if perRequestMode {
			cost = inflightMaxPerRequestPrice(resolved) * float64(units) * imageRate
		}
		if d.Billing != nil {
			groupPrices := ImagePriceConfigFromAPIKey(apiKey)
			tiers := [...]string{domain.ImageBillingSize1K, domain.ImageBillingSize2K, domain.ImageBillingSize4K, domain.ImageBillingSize8K}
			n := 3
			if (groupPrices != nil && groupPrices.Price8K != nil) || isGeminiNanoBanana3Model(model) {
				n++
			}
			for _, tier := range tiers[:n] {
				if b := d.Billing.CalculateImageCost(model, tier, units, groupPrices, imageRate); b != nil && b.ActualCost > cost {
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
		if d.Billing != nil {
			if b, err := d.Billing.CalculateVideoCost(model, req.VideoResolution, units, req.VideoDurationSeconds, VideoPriceConfigFromAPIKey(apiKey), mediaRate); err == nil && b != nil && b.ActualCost > cost {
				cost = b.ActualCost
			}
		}
	default:
		if perRequestMode {
			rate := textRate
			if resolved.Mode == domain.BillingModeImage {
				rate = imageRate
			}
			cost = inflightMaxPerRequestPrice(resolved) * float64(units) * rate
		} else if req.Kind != InflightEstimatePerRequest {
			cost = tokenCost()
		}
	}
	if req.SearchCalls > 0 && d.Billing != nil {
		if b := d.Billing.CalculateWebSearchCost(req.SearchCalls, WebSearchPricePerCallFromAPIKey(apiKey), textRate); b != nil && b.ActualCost > 0 {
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
func (d InflightEstimateDeps) Estimate(ctx context.Context, apiKey *domain.APIKey, req InflightEstimateRequest) (float64, bool) {
	d.Billing = nilcontract.Normalize(d.Billing)
	d.Resolver = nilcontract.Normalize(d.Resolver)
	if apiKey == nil || apiKey.User == nil {
		return 0, false
	}
	if req.Model == "" {
		return 0, true
	}
	pricingAt, _ := ctx.Value(domain.TokenRequestPricingAtCtxKey{}).(time.Time)
	if pricingAt.IsZero() {
		pricingAt = timezone.Now()
	}
	textRate, imageRate := d.rates(ctx, apiKey, pricingAt)
	if textRate <= 0 && imageRate <= 0 {
		return 0, true
	}
	primary, fallbacks := inflightBillingModelCandidates(ctx, d, apiKey, req.Model)
	best := 0.0
	for _, m := range primary {
		if c := d.estimateOne(ctx, apiKey, m, req, textRate, imageRate, pricingAt); c > best {
			best = c
		}
	}
	// composite 分组的别名可能命中家族模糊价，与渠道映射后的具体模型一起取最高。
	if best <= 0 || (apiKey.Group != nil && apiKey.Group.Platform == domain.PlatformComposite) {
		for _, m := range fallbacks {
			if c := d.estimateOne(ctx, apiKey, m, req, textRate, imageRate, pricingAt); c > best {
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

func satAddInt(a, b int) int {
	if a <= 0 {
		return b
	}
	if b <= 0 {
		return a
	}
	if a > math.MaxInt-b {
		return math.MaxInt
	}
	return a + b
}
func satMulInt(a, b int) int {
	if a <= 0 || b <= 0 {
		return 0
	}
	if a > math.MaxInt/b {
		return math.MaxInt
	}
	return a * b
}

// estimateTurns prices each replay separately, using one frozen pricing instant
// and one resolved price card for all rounds.
func (d InflightEstimateDeps) estimateTurns(ctx context.Context, apiKey *domain.APIKey, model string, req InflightEstimateRequest, resolved *domain.ResolvedPricing, inputTokens, outputTokens int, textRate float64, pricingAt time.Time) float64 {
	const defaultInflightMultiTurnMaxInputTokens = 200000
	engine, _ := d.Billing.(AccountStatsBillingEngine)
	resolver, _ := d.Resolver.(CostPricingResolver)
	effectiveTier := ""
	switch NormalizeBillingServiceTier(req.ServiceTier) {
	case "ultrafast":
		effectiveTier = "ultrafast"
	case "priority", "fast":
		if apiKey == nil || apiKey.Group == nil || !apiKey.Group.FreeOpenAIFast {
			effectiveTier = "priority"
		}
	}
	if (req.Turns > 1 || req.ExtraTurnBodyBytes > 0) && apiKey != nil && apiKey.Group != nil {
		if apiKey.Group.ForceOpenAIUltrafast && (domain.IsOpenAIGPT6AstraModel(model) || domain.IsOpenAIGPT61SolModel(model) || domain.IsOpenAIGPT62Model(model)) {
			effectiveTier = "ultrafast"
		} else if effectiveTier == "" && apiKey.Group.ForceOpenAIFast && !apiKey.Group.FreeOpenAIFast {
			effectiveTier = "priority"
		}
	}
	tokenCostForTurn := func(inTok, outTok int) float64 {
		var baseCost float64
		var pricing *domain.ModelPricing
		if resolved != nil && (resolved.Mode == domain.BillingModeToken || resolved.Mode == "") && d.Resolver != nil {
			pricing = d.Resolver.GetIntervalPricing(resolved, inTok)
		}
		if pricing == nil && d.Billing != nil {
			pricing, _ = d.Billing.GetModelPricing(model)
		}
		if pricing != nil {
			baseCost = (float64(inTok)*pricing.InputPricePerToken + float64(outTok)*pricing.OutputPricePerToken) * textRate * resolvedChannelTimeMultiplier(resolved, pricingAt)
		}
		if engine != nil && (resolved != nil || resolver == nil) {
			best := baseCost
			evalEffort := func(effort string) {
				costInput := CostInput{
					Ctx:             ctx,
					Model:           model,
					Tokens:          domain.UsageTokens{InputTokens: inTok, OutputTokens: outTok},
					RequestCount:    1,
					RateMultiplier:  textRate,
					PricingAt:       pricingAt,
					ServiceTier:     effectiveTier,
					ReasoningEffort: effort,
					Resolver:        resolver,
					Resolved:        resolved,
				}
				if apiKey != nil && apiKey.Group != nil {
					costInput.GroupID = &apiKey.Group.ID
					costInput.Group = apiKey.Group
				}
				if b, err := engine.CalculateCostUnified(costInput); err == nil && b != nil && inflightValidCost(b.ActualCost) && b.ActualCost > best {
					best = b.ActualCost
				}
			}
			evalEffort(req.ReasoningEffort)
			if strings.EqualFold(req.ReasoningEffort, "max") {
				evalEffort("xhigh")
			}
			return best
		}
		return baseCost
	}
	turns := min(max(req.Turns, 1), openaivideo.MaxInferenceTurns)
	extra := req.ExtraTurnBodyBytes
	if extra < 0 {
		extra = 0
	}
	extraTokens := min(extra/inflightInputBytesPerTokenEstimate, defaultInflightMultiTurnMaxInputTokens)
	var sum float64
	for turn := 0; turn < turns; turn++ {
		if turn > 0 {
			replayTokens := satMulInt(turn, outputTokens)
			tIn := satAddInt(inputTokens, satAddInt(extraTokens, replayTokens))
			sum += tokenCostForTurn(tIn, outputTokens)
			continue
		}
		sum += tokenCostForTurn(inputTokens, outputTokens)
	}
	return sum
}
