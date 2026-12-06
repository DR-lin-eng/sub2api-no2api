package gateway

import (
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func TestAddGrokSearchSurchargeIsAdditive(t *testing.T) {
	t.Parallel()
	svc := &OpenAIGatewayService{billingService: nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingServiceWithFallbackPrices(nil, nil))}
	price := 10.0
	apiKey := &domain.APIKey{Group: &domain.Group{SearchPricePer1k: &price}}

	base := &appbilling.CostBreakdown{TotalCost: 1, ActualCost: 2, BillingMode: string(domain.BillingModeToken)}
	got := svc.addGrokSearchSurcharge(base, &domain.OpenAIForwardResult{SearchCount: 2}, apiKey, 1.5)
	require.Same(t, base, got)
	require.InDelta(t, 1.02, got.TotalCost, 1e-12)
	require.InDelta(t, 2.03, got.ActualCost, 1e-12)
	require.Equal(t, string(domain.BillingModeToken), got.BillingMode)

	untouched := &appbilling.CostBreakdown{TotalCost: 1, ActualCost: 1}
	require.Same(t, untouched, svc.addGrokSearchSurcharge(untouched, &domain.OpenAIForwardResult{}, apiKey, 1))
	require.InDelta(t, 1, untouched.TotalCost, 1e-12)

	searchOnly := svc.addGrokSearchSurcharge(nil, &domain.OpenAIForwardResult{SearchCount: 1}, &domain.APIKey{}, 1)
	require.InDelta(t, 0.005, searchOnly.TotalCost, 1e-12)
}
