package service

import (
	"context"
	"fmt"
	"math"
	"strings"
)

// Ark Seedance bills completion tokens of roughly width*height*fps*seconds/1024.
// These pixel areas are the largest output of each resolution tier across
// Ark's aspect ratios; the margin covers rounding and frame-count drift.
var arkVideoTierPixelArea = map[string]int{
	VideoBillingResolution480P:  992 * 432,
	VideoBillingResolution720P:  1470 * 630,
	VideoBillingResolution1080P: 2206 * 946,
}

const (
	arkVideoTokenEstimateFPS    = 24
	arkVideoTokenEstimateMargin = 1.1
)

// EstimateMultimodalVideoCompletionTokens returns the token reservation used
// for a token-priced video hold before Ark reports actual usage.
func EstimateMultimodalVideoCompletionTokens(resolution string, durationSeconds int) int {
	area := arkVideoTierPixelArea[NormalizeVideoBillingResolutionOrDefault(resolution)]
	seconds := NormalizeVideoBillingDurationSecondsOrDefault(durationSeconds)
	return int(math.Ceil(float64(area*arkVideoTokenEstimateFPS*seconds) / 1024 * arkVideoTokenEstimateMargin))
}

// multimodalVideoTokenPricing reports whether a multimodal video model is
// explicitly priced per output token by an admin channel entry. This is the
// opt-in: token mode was not billable for multimodal video before.
func multimodalVideoTokenPricing(resolved *ResolvedPricing, multimodal bool) bool {
	return multimodal && resolved != nil && resolved.Source == PricingSourceChannel && resolved.Mode == BillingModeToken
}

func (s *OpenAIGatewayService) calculateMultimodalVideoTokenCost(
	ctx context.Context,
	billingModel string,
	apiKey *APIKey,
	result *OpenAIForwardResult,
	resolved *ResolvedPricing,
	multiplier float64,
) (*CostBreakdown, error) {
	tokens := result.VideoCompletionTokens
	if tokens <= 0 {
		tokens = EstimateMultimodalVideoCompletionTokens(result.VideoResolution, result.VideoDurationSeconds)
	}
	gid := apiKey.Group.ID
	cost, err := s.billingService.CalculateCostUnified(CostInput{
		Ctx: ctx, Model: billingModel, GroupID: &gid, Group: apiKey.Group,
		Tokens:         UsageTokens{OutputTokens: tokens},
		RateMultiplier: multiplier, Resolver: s.resolver, Resolved: resolved,
	})
	if err != nil {
		return nil, fmt.Errorf("video price is not configured: model=%q token pricing: %w", strings.TrimSpace(billingModel), err)
	}
	if cost == nil || cost.TotalCost <= 0 {
		return nil, fmt.Errorf("video price is not configured: model=%q token pricing has no output price", strings.TrimSpace(billingModel))
	}
	cost.BillingMode = string(BillingModeToken)
	return cost, nil
}

// multimodalVideoTokenSettlementRatio scales a token-priced hold to the tokens
// Ark reported. Prices are linear in tokens and the reservation is recomputed
// from the hold's own resolution and duration, so replay stays deterministic.
// Missing usage keeps the full reservation; usage above it is capped.
func multimodalVideoTokenSettlementRatio(record *BalanceHoldRecord, actualTokens int) float64 {
	estimate := EstimateMultimodalVideoCompletionTokens(record.Resolution, record.DurationSeconds)
	if actualTokens <= 0 || estimate <= 0 {
		return 1
	}
	return math.Min(1, float64(actualTokens)/float64(estimate))
}
