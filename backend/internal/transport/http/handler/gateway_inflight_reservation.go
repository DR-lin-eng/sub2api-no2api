package handler

import (
	"context"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/tidwall/gjson"
)

// inflightReservationEstimator 估算单请求在途预留金额（USD）；false 表示无法定价。
type inflightReservationEstimator interface {
	EstimateInflightReservation(ctx context.Context, apiKey *domain.APIKey, req appbilling.InflightEstimateRequest) (float64, bool)
}

var inflightMaxOutputTokenPaths = []string{"max_tokens", "max_completion_tokens", "max_output_tokens", "generationConfig.maxOutputTokens", "generation_config.max_output_tokens"}

// requestMaxOutputTokens 提取请求的输出 token 上限（Anthropic / OpenAI Chat / Responses / Gemini）。
func requestMaxOutputTokens(body []byte) int {
	for _, v := range gjson.GetManyBytes(body, inflightMaxOutputTokenPaths...) {
		if v.Type == gjson.Number && v.Int() > 0 {
			return int(v.Int())
		}
	}
	return 0
}

func inflightNoop() {}

// reserveInflightBalance 在计费资格复查之后登记余额模式的在途预留，返回幂等释放函数。
// fixed 模式预留 amount_usd；model 模式按 estimate 估价，无法定价时回退到 amount_usd，
// 仍无金额时放行（fail_closed_on_unpriced=true 时拒绝）。估价输入只在 model 模式下求值。
func reserveInflightBalance(
	ctx context.Context,
	billing *appbilling.BillingCacheService,
	estimator inflightReservationEstimator,
	apiKey *domain.APIKey,
	subscription *domain.UserSubscription,
	estimate func() appbilling.InflightEstimateRequest,
) (func(), error) {
	if billing == nil || apiKey == nil || apiKey.User == nil {
		return inflightNoop, nil
	}
	cfg, enabled := billing.InflightReservationSettings()
	if !enabled {
		return inflightNoop, nil
	}
	if !cfg.EstimatesPerModel() || estimator == nil || estimate == nil {
		return billing.ReserveInflightBalance(ctx, apiKey.User, apiKey.Group, subscription)
	}
	if apiKey.Group != nil && apiKey.Group.IsSubscriptionType() && subscription != nil {
		return inflightNoop, nil
	}
	amount, priced := estimator.EstimateInflightReservation(ctx, apiKey, estimate())
	if !priced {
		amount = cfg.AmountUSD
		if amount <= 0 && cfg.FailClosedOnUnpriced {
			return inflightNoop, appbilling.ErrBalanceHoldInsufficientBalance
		}
	}
	return billing.ReserveInflightAmount(ctx, apiKey.User, apiKey.Group, subscription, amount)
}

// tokenInflightEstimate 是文本类请求的估价输入。
func tokenInflightEstimate(model string, body []byte) func() appbilling.InflightEstimateRequest {
	return func() appbilling.InflightEstimateRequest {
		return appbilling.InflightEstimateRequest{Model: model, BodyBytes: len(body), MaxTokens: requestMaxOutputTokens(body)}
	}
}

// grokMediaInflightEstimate 是媒体生成请求的估价输入；状态/内容查询不预留，
// 避免余额预留拦截用户取回已付费结果。
func grokMediaInflightEstimate(endpoint grokupstream.GrokMediaEndpoint, model string, info grokupstream.GrokMediaRequestInfo, bodyBytes int) func() appbilling.InflightEstimateRequest {
	return func() appbilling.InflightEstimateRequest {
		if !endpoint.IsGenerationRequest() {
			return appbilling.InflightEstimateRequest{}
		}
		if endpoint.IsVideoGenerationRequest() {
			return appbilling.InflightEstimateRequest{
				Model: model, BodyBytes: bodyBytes, Kind: appbilling.InflightEstimateVideo, Units: 1,
				VideoResolution: info.Resolution, VideoDurationSeconds: info.DurationSeconds,
			}
		}
		return appbilling.InflightEstimateRequest{Model: model, BodyBytes: bodyBytes, Kind: appbilling.InflightEstimateImage, Units: info.N}
	}
}

// A video can require several turns and a legacy upstream may reject the
// output limit. Reserve the configured per-turn allowance even for small limits.
func videoReadInflightEstimate(model string, body []byte) func() appbilling.InflightEstimateRequest {
	return func() appbilling.InflightEstimateRequest {
		req := appbilling.InflightEstimateRequest{Model: model, BodyBytes: len(body), Turns: openaivideo.MaxInferenceTurns, ExtraTurnBodyBytes: openaivideo.DefaultMaxTurnFrameBytes, ServiceTier: gjson.GetBytes(body, "service_tier").String()}
		if effort := gatewaycore.RequestedReasoningEffortFromBody(body); effort != nil {
			req.ReasoningEffort = *effort
		}
		return req
	}
}
