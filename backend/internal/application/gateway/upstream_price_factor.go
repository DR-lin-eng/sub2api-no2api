package gateway

import (
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// applyUpstreamPriceFactor scales default-priced (LiteLLM/fallback) token cost
// by the upstream endpoint price multiplier. Group and channel prices set by
// the administrator are final, and non-token billing modes are untouched.
func ApplyUpstreamPriceFactor(cost *appbilling.CostBreakdown, result *domain.ForwardResult, resolved *domain.ResolvedPricing) {
	factor := result.UpstreamPriceFactor()
	if cost == nil || factor == 1 || isExplicitAdminPricing(resolved) {
		return
	}
	if cost.BillingMode != "" && cost.BillingMode != string(domain.BillingModeToken) {
		return
	}
	appbilling.ApplyCostBreakdownMultiplier(cost, factor)
}

// legacyLongContextOpts returns the pre-catalog Gemini marginal long-context
// rule only when pricing.gemini_legacy_marginal_long_context is set; otherwise
// the catalog ladder of the billing model applies like any other request.
func (s *GatewayService) legacyLongContextOpts(input *RecordUsageLongContextInput) *RecordUsageOpts {
	if s == nil || s.cfg == nil || !s.cfg.Pricing.GeminiLegacyMarginalLongContext {
		return nil
	}
	return &RecordUsageOpts{
		LongContextThreshold:  input.LongContextThreshold,
		LongContextMultiplier: input.LongContextMultiplier,
	}
}
