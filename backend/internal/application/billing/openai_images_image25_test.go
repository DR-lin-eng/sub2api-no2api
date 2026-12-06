//go:build unit

package billing

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGPTImage25FallbackPricingIsDistinctFromGPTImage2(t *testing.T) {
	svc := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"gpt-image-2": {InputCostPerToken: 5e-6, InputCostPerImageToken: 8e-6, OutputCostPerImageToken: 3e-5},
	}}
	pricing := svc.GetModelPricing("gpt-image-2.5-flare-2026-09-08")
	require.NotNil(t, pricing)
	require.Equal(t, 5e-6, pricing.InputCostPerToken)
	require.Equal(t, 8e-6, pricing.InputCostPerImageToken)
	require.Equal(t, 3e-5, pricing.OutputCostPerImageToken)
	custom := &LiteLLMModelPricing{InputCostPerToken: 7e-6}
	svc.pricingData["gpt-image-2.5-flare-2026-09-08"] = custom
	require.Same(t, custom, svc.GetModelPricing("gpt-image-2.5-flare-2026-09-08"))
}
