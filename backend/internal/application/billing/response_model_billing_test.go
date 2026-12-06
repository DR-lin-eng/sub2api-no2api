//go:build unit

package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestBillingServiceHasIdentifiedTokenPricing_RejectsGuessesAndImageOnlyEntries(t *testing.T) {
	t.Parallel()
	pricingService := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"token-model": {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6},
		"image-only":  {OutputCostPerImage: 0.02, TokenPricingAbsent: true},
	}}
	billing := NewBillingService(&config.Config{}, pricingService)

	require.True(t, billing.HasIdentifiedTokenPricing(" token-model "))
	require.True(t, billing.HasIdentifiedTokenPricing("CLAUDE-SONNET-4"))
	require.False(t, billing.HasIdentifiedTokenPricing("image-only"))
	require.False(t, billing.HasIdentifiedTokenPricing("totally-made-up-haiku-v9"))
	require.False(t, billing.HasIdentifiedTokenPricing("unknown-gpt-99"))
	require.False(t, billing.HasIdentifiedTokenPricing(""))
	require.False(t, billing.HasIdentifiedTokenPricing("grok-2-image-1212"))
	require.False(t, billing.HasIdentifiedTokenPricing("grok-2-audio"))
	require.False(t, billing.HasIdentifiedTokenPricing("grok-5-video"))
}
