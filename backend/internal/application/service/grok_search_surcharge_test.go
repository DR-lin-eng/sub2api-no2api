package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCalculateSearchCost(t *testing.T) {
	t.Parallel()
	svc := &BillingService{}
	free, custom, negative := 0.0, 10.0, -1.0

	require.Zero(t, svc.CalculateSearchCost(0, nil, 1).TotalCost)
	require.InDelta(t, 0.015, svc.CalculateSearchCost(3, nil, 1).TotalCost, 1e-12)
	require.InDelta(t, 0.03, svc.CalculateSearchCost(3, nil, 2).ActualCost, 1e-12)
	require.Zero(t, svc.CalculateSearchCost(3, &free, 1).TotalCost)
	require.Zero(t, svc.CalculateSearchCost(3, &negative, 1).TotalCost)
	require.InDelta(t, 0.03, svc.CalculateSearchCost(3, &custom, 1).TotalCost, 1e-12)
	require.Zero(t, svc.CalculateSearchCost(3, &custom, -1).ActualCost)
}

func TestAddGrokSearchSurchargeIsAdditive(t *testing.T) {
	t.Parallel()
	svc := &OpenAIGatewayService{billingService: &BillingService{}}
	price := 10.0
	apiKey := &APIKey{Group: &Group{SearchPricePer1k: &price}}

	base := &CostBreakdown{TotalCost: 1, ActualCost: 2, BillingMode: string(BillingModeToken)}
	got := svc.addGrokSearchSurcharge(base, &OpenAIForwardResult{SearchCount: 2}, apiKey, 1.5)
	require.Same(t, base, got)
	require.InDelta(t, 1.02, got.TotalCost, 1e-12)
	require.InDelta(t, 2.03, got.ActualCost, 1e-12)
	require.Equal(t, string(BillingModeToken), got.BillingMode)

	untouched := &CostBreakdown{TotalCost: 1, ActualCost: 1}
	require.Same(t, untouched, svc.addGrokSearchSurcharge(untouched, &OpenAIForwardResult{}, apiKey, 1))
	require.InDelta(t, 1, untouched.TotalCost, 1e-12)

	searchOnly := svc.addGrokSearchSurcharge(nil, &OpenAIForwardResult{SearchCount: 1}, &APIKey{}, 1)
	require.InDelta(t, 0.005, searchOnly.TotalCost, 1e-12)
}

func TestGrokSearchStreamCounter(t *testing.T) {
	t.Parallel()
	done := `{"type":"response.output_item.done","item":{"type":"web_search_call","id":"ws_1"}}`

	off := newGrokSearchStreamCounter(&Account{Platform: PlatformOpenAI})
	off.Observe(done)
	require.Zero(t, off.Count())

	on := newGrokSearchStreamCounter(&Account{Platform: PlatformGrok})
	on.Observe(`{"type":"response.output_text.delta","delta":"web_search_call"}`)
	on.Observe(done)
	on.Observe(done)
	require.Equal(t, 1, on.Count())
	on.Observe(`{"type":"response.completed","response":{"output":[{"type":"web_search_call","id":"ws_1"}],"usage":{"server_side_tool_usage_details":{"web_search_calls":3}}}}`)
	require.Equal(t, 3, on.Count())
}
