package service

// applyUpstreamPriceFactor scales default-priced (LiteLLM/fallback) token cost
// by the upstream endpoint price multiplier. Group and channel prices set by
// the administrator are final, and non-token billing modes are untouched.
func applyUpstreamPriceFactor(cost *CostBreakdown, result *ForwardResult, resolved *ResolvedPricing) {
	factor := result.upstreamPriceFactor()
	if cost == nil || factor == 1 || isExplicitAdminPricing(resolved) {
		return
	}
	if cost.BillingMode != "" && cost.BillingMode != string(BillingModeToken) {
		return
	}
	applyCostBreakdownMultiplier(cost, factor)
}

// legacyLongContextOpts returns the pre-catalog Gemini marginal long-context
// rule only when pricing.gemini_legacy_marginal_long_context is set; otherwise
// the catalog ladder of the billing model applies like any other request.
func (s *GatewayService) legacyLongContextOpts(input *RecordUsageLongContextInput) *recordUsageOpts {
	if s == nil || s.cfg == nil || !s.cfg.Pricing.GeminiLegacyMarginalLongContext {
		return nil
	}
	return &recordUsageOpts{
		LongContextThreshold:  input.LongContextThreshold,
		LongContextMultiplier: input.LongContextMultiplier,
	}
}
