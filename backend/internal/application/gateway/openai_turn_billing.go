package gateway

import (
	"context"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Keep the billable tier on every turn. Free Fast changes only the customer
// calculation and never mutates the result retained for cost or retries.
func standardFastTurns(result *domain.OpenAIForwardResult, key *domain.APIKey, account *domain.Account, tier string) (*domain.OpenAIForwardResult, bool) {
	if len(result.TurnUsages) == 0 {
		return result, groupBillsOpenAIFastAtStandard(key, account, tier)
	}
	var standard *domain.OpenAIForwardResult
	for i, t := range result.TurnUsages {
		if t.ServiceTier == nil || !groupBillsOpenAIFastAtStandard(key, account, *t.ServiceTier) {
			continue
		}
		if standard == nil {
			v := *result
			v.TurnUsages = append([]domain.OpenAITurnUsage(nil), result.TurnUsages...)
			standard = &v
		}
		standard.TurnUsages[i].ServiceTier = nil
	}
	return standard, standard != nil
}

func (s *OpenAIGatewayService) calculateResultTokenCost(
	ctx context.Context, result *domain.OpenAIForwardResult, key *domain.APIKey, model string, multiplier float64, image *float64, tokens domain.UsageTokens, tier, effort string, longEnabled, exempt bool, resolved *domain.ResolvedPricing,
) (*appbilling.CostBreakdown, *domain.ResolvedPricing, error) {
	if resolved == nil && s.resolver != nil && key.Group != nil {
		resolved = s.resolver.Resolve(ctx, domain.PricingInput{Model: model, GroupID: &key.Group.ID, Group: key.Group})
	}
	if result != nil && result.ImageCount == 0 && !result.ImageCountUnmeasured && tokens.ImageOutputTokens == 0 && resolved != nil && resolved.Mode == domain.BillingModeImage {
		return &appbilling.CostBreakdown{BillingMode: string(domain.BillingModeImage)}, resolved, nil
	}
	if result == nil || len(result.TurnUsages) == 0 {
		return s.calculateOpenAIRecordUsageTokenCost(ctx, key, model, multiplier, image, tokens, tier, effort, longEnabled, exempt, resolved)
	}
	// Per-request prices are applied once using the largest input window.
	once := resolved != nil && resolved.Mode != "" && resolved.Mode != domain.BillingModeToken
	var total appbilling.CostBreakdown
	largest := -1
	for _, turn := range result.TurnUsages {
		current := turn.BillingUsageTokens()
		served := ""
		if turn.ServiceTier != nil {
			served = *turn.ServiceTier
		}
		if once {
			if n := current.InputTokens + current.CacheCreationTokens + current.CacheReadTokens; n > largest {
				tokens, tier, largest = current, served, n
			}
			continue
		}
		cost, _, err := s.calculateOpenAIRecordUsageTokenCost(ctx, key, model, multiplier, image, current, served, effort, longEnabled, exempt, resolved)
		if err != nil {
			return nil, resolved, err
		}
		total.InputCost += cost.InputCost
		total.ImageInputCost += cost.ImageInputCost
		total.OutputCost += cost.OutputCost
		total.ImageOutputCost += cost.ImageOutputCost
		total.CacheCreationCost += cost.CacheCreationCost
		total.CacheReadCost += cost.CacheReadCost
		total.TotalCost += cost.TotalCost
		total.ActualCost += cost.ActualCost
		total.LongContextBillingApplied = total.LongContextBillingApplied || cost.LongContextBillingApplied
		total.BillingMode = cost.BillingMode
	}
	if once {
		return s.calculateOpenAIRecordUsageTokenCost(ctx, key, model, multiplier, image, tokens, tier, effort, longEnabled, exempt, resolved)
	}
	return &total, resolved, nil
}
