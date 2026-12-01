package handler

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/tidwall/gjson"
)

// inflightReservationEstimator 估算单请求在途预留金额（USD）；false 表示无法定价。
type inflightReservationEstimator interface {
	EstimateInflightReservation(ctx context.Context, apiKey *service.APIKey, req service.InflightEstimateRequest) (float64, bool)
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
	billing *service.BillingCacheService,
	estimator inflightReservationEstimator,
	apiKey *service.APIKey,
	subscription *service.UserSubscription,
	estimate func() service.InflightEstimateRequest,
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
			return inflightNoop, service.ErrBalanceHoldInsufficientBalance
		}
	}
	return billing.ReserveInflightAmount(ctx, apiKey.User, apiKey.Group, subscription, amount)
}

// tokenInflightEstimate 是文本类请求的估价输入。
func tokenInflightEstimate(model string, body []byte) func() service.InflightEstimateRequest {
	return func() service.InflightEstimateRequest {
		return service.InflightEstimateRequest{Model: model, BodyBytes: len(body), MaxTokens: requestMaxOutputTokens(body)}
	}
}

// grokMediaInflightEstimate 是媒体生成请求的估价输入；状态/内容查询不预留，
// 避免余额预留拦截用户取回已付费结果。
func grokMediaInflightEstimate(endpoint service.GrokMediaEndpoint, model string, info service.GrokMediaRequestInfo, bodyBytes int) func() service.InflightEstimateRequest {
	return func() service.InflightEstimateRequest {
		if !endpoint.IsGenerationRequest() {
			return service.InflightEstimateRequest{}
		}
		if endpoint.IsVideoGenerationRequest() {
			return service.InflightEstimateRequest{
				Model: model, BodyBytes: bodyBytes, Kind: service.InflightEstimateVideo, Units: 1,
				VideoResolution: info.Resolution, VideoDurationSeconds: info.DurationSeconds,
			}
		}
		return service.InflightEstimateRequest{Model: model, BodyBytes: bodyBytes, Kind: service.InflightEstimateImage, Units: info.N}
	}
}
