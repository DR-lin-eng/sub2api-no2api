package grok

import (
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCalculateSearchCost(t *testing.T) {
	t.Parallel()
	svc := appbilling.NewBillingServiceWithFallbackPrices(nil, nil)
	free, custom, negative := 0.0, 10.0, -1.0

	require.Zero(t, svc.CalculateSearchCost(0, nil, 1).TotalCost)
	require.InDelta(t, 0.015, svc.CalculateSearchCost(3, nil, 1).TotalCost, 1e-12)
	require.InDelta(t, 0.03, svc.CalculateSearchCost(3, nil, 2).ActualCost, 1e-12)
	require.Zero(t, svc.CalculateSearchCost(3, &free, 1).TotalCost)
	require.Zero(t, svc.CalculateSearchCost(3, &negative, 1).TotalCost)
	require.InDelta(t, 0.03, svc.CalculateSearchCost(3, &custom, 1).TotalCost, 1e-12)
	require.Zero(t, svc.CalculateSearchCost(3, &custom, -1).ActualCost)
}

func TestGrokSearchStreamCounter(t *testing.T) {
	t.Parallel()
	done := `{"type":"response.output_item.done","item":{"type":"web_search_call","id":"ws_1"}}`

	off := NewGrokSearchStreamCounter(&domain.Account{Platform: domain.PlatformOpenAI})
	off.Observe(done)
	require.Zero(t, off.Count())

	on := NewGrokSearchStreamCounter(&domain.Account{Platform: domain.PlatformGrok})
	on.Observe(`{"type":"response.output_text.delta","delta":"web_search_call"}`)
	on.Observe(done)
	on.Observe(done)
	require.Equal(t, 1, on.Count())
	on.Observe(`{"type":"response.completed","response":{"output":[{"type":"web_search_call","id":"ws_1"}],"usage":{"server_side_tool_usage_details":{"web_search_calls":3}}}}`)
	require.Equal(t, 3, on.Count())
}
