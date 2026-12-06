//go:build unit

package billing

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGeminiArgonExplicitTierPriceTakesPrecedence(t *testing.T) {
	base := &LiteLLMModelPricing{InputCostPerToken: 2e-6}
	exact := &LiteLLMModelPricing{InputCostPerToken: 3e-6}
	svc := &PricingService{pricingData: map[string]*LiteLLMModelPricing{"gemini-4-argon": base, "gemini-4-argon-low": exact}}
	require.Same(t, exact, svc.GetModelPricing("models/gemini-4-argon-low"))
	require.Same(t, base, svc.GetModelPricing("publishers/google/models/gemini-4-argon-high"))
}
