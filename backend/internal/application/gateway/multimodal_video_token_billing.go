package gateway

import (
	"context"
	"fmt"
	"math"
	"strings"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
)

// Ark Seedance bills completion tokens of roughly width*height*fps*seconds/1024.
// These pixel areas are the largest output of each resolution tier across
// Ark's aspect ratios; the margin covers rounding and frame-count drift.
var arkVideoTierPixelArea = map[string]int{
	domain.VideoBillingResolution480P:  992 * 432,
	domain.VideoBillingResolution720P:  1470 * 630,
	domain.VideoBillingResolution1080P: 2206 * 946,
}

const (
	arkVideoTokenEstimateFPS    = 24
	arkVideoTokenEstimateMargin = 1.1
)

// EstimateMultimodalVideoCompletionTokens returns the token reservation used
// for a token-priced video hold before Ark reports actual usage.
func EstimateMultimodalVideoCompletionTokens(resolution string, durationSeconds int) int {
	area := arkVideoTierPixelArea[domain.NormalizeVideoBillingResolutionOrDefault(resolution)]
	seconds := domain.NormalizeVideoBillingDurationSecondsOrDefault(durationSeconds)
	return int(math.Ceil(float64(area*arkVideoTokenEstimateFPS*seconds) / 1024 * arkVideoTokenEstimateMargin))
}

// New Seedance holds remember this denominator in PostgreSQL. Earlier
// channel-token holds must keep the estimator above byte-for-byte stable.
func seedanceReservedTokens(result *domain.OpenAIForwardResult) int {
	if result.SeedanceModel == "" {
		return EstimateMultimodalVideoCompletionTokens(result.VideoResolution, result.VideoDurationSeconds)
	}
	seconds := result.VideoDurationSeconds
	if result.VideoHasInput {
		// No reliable input duration is available before Ark processes an
		// external reference. Budget its maximum total input duration once.
		seconds += mediaprotocol.SeedanceMaxSeconds(result.SeedanceModel)
	}
	area := arkVideoTierPixelArea[result.VideoResolution]
	switch result.VideoResolution {
	case "720p":
		area = 1112 * 834
	case mediaprotocol.Seedance4K:
		area = 3326 * 2494
	}
	return int(math.Ceil(float64(area*arkVideoTokenEstimateFPS*seconds) / 1024 * arkVideoTokenEstimateMargin))
}

func multimodalVideoTokenPricing(resolved *domain.ResolvedPricing, multimodal bool) bool {
	return multimodal && isExplicitAdminPricing(resolved) && resolved.Mode == domain.BillingModeToken
}

func (s *OpenAIGatewayService) calculateMultimodalVideoTokenCost(
	ctx context.Context,
	billingModel string,
	apiKey *domain.APIKey,
	result *domain.OpenAIForwardResult,
	resolved *domain.ResolvedPricing,
	multiplier float64,
) (*appbilling.CostBreakdown, error) {
	tokens := result.VideoCompletionTokens
	if tokens <= 0 {
		tokens = seedanceReservedTokens(result)
	}
	if tokens <= 0 {
		return nil, fmt.Errorf("video price is not configured: invalid token estimate for %q", billingModel)
	}
	// A token entry with no output rate inherits the provider matrix, not
	// the generic 720p catalog preview. Explicit zero remains an invalid
	// token price, as on the existing video path.
	if resolved == nil || (result.SeedanceModel != "" && resolved.ChannelPricing != nil &&
		resolved.ChannelPricing.OutputPrice == nil && len(resolved.ChannelPricing.Intervals) == 0) {
		price, currency := s.billingService.SeedanceVideoPricing(result.SeedanceModel, result.VideoResolution, result.VideoHasInput)
		if price == nil || price.OutputPricePerToken <= 0 {
			return nil, fmt.Errorf("video price is not configured: model=%q has no Seedance output price", billingModel)
		}
		total := float64(tokens) * price.OutputPricePerToken
		if resolved != nil && resolved.Source == appbilling.PricingSourceChannel {
			total *= resolved.ChannelPricing.TimePricing.MultiplierAt(openAIUsagePricingAt(nil))
		}
		return &appbilling.CostBreakdown{
			TotalCost: total, OutputCost: total, ActualCost: total * math.Max(0, multiplier),
			Currency: currency, BillingMode: string(domain.BillingModeToken), ReservedOutputTokens: tokens,
		}, nil
	}
	if resolved.ChannelPricing != nil && resolved.ChannelPricing.OutputPrice == nil && len(resolved.ChannelPricing.Intervals) == 0 {
		return nil, fmt.Errorf("video price is not configured: model=%q token pricing requires an output price", billingModel)
	}
	gid := apiKey.Group.ID
	cost, err := s.billingService.CalculateCostUnified(appbilling.CostInput{
		Ctx: ctx, Model: billingModel, GroupID: &gid, Group: apiKey.Group,
		Tokens:         domain.UsageTokens{OutputTokens: tokens},
		RateMultiplier: multiplier, Resolver: s.resolver, Resolved: resolved,
	})
	if err != nil {
		return nil, fmt.Errorf("video price is not configured: model=%q token pricing: %w", strings.TrimSpace(billingModel), err)
	}
	if cost == nil || cost.TotalCost <= 0 {
		return nil, fmt.Errorf("video price is not configured: model=%q token pricing has no output price", strings.TrimSpace(billingModel))
	}
	cost.BillingMode = string(domain.BillingModeToken)
	cost.ReservedOutputTokens = tokens
	return cost, nil
}

// multimodalVideoTokenSettlementRatio scales a token-priced hold to the tokens
// Ark reported. Use the creation-time estimate, even after a restart,
// price change or currency switch. Zero identifies legacy holds.
// Missing usage keeps the full reservation; usage above it is capped.
func MultimodalVideoTokenSettlementRatio(record *domain.BalanceHoldRecord, actualTokens int) float64 {
	estimate := record.ReservedOutputTokens
	if estimate <= 0 {
		estimate = EstimateMultimodalVideoCompletionTokens(record.Resolution, record.DurationSeconds)
	}
	if actualTokens <= 0 || estimate <= 0 {
		return 1
	}
	return math.Min(1, float64(actualTokens)/float64(estimate))
}
