//go:build unit

package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestUpstreamSyncGeminiFlashFallbackPricing(t *testing.T) {
	svc := &BillingService{fallbackPrices: make(map[string]*domain.ModelPricing)}
	svc.initFallbackPricing()
	for _, model := range []string{"gemini-3.7-flash", "gemini-3.7-flash-high", "gemini-3.8-flash", "gemini-3.8-flash-tiered"} {
		price := svc.GetFallbackPricing(model)
		require.NotNil(t, price)
		require.Equal(t, 1.5e-6, price.InputPricePerToken)
		require.Equal(t, 7.5e-6, price.OutputPricePerToken)
	}
}

func TestUpstreamSyncGLMPricing(t *testing.T) {
	service := &BillingService{fallbackPrices: make(map[string]*domain.ModelPricing)}
	service.initFallbackPricing()
	for _, model := range []string{"glm-5.3-flash", "zai/glm-5.3flash"} {
		price := service.GetFallbackPricing(model)
		require.NotNil(t, price)
		require.Equal(t, 0.15e-6, price.InputPricePerToken)
		require.Equal(t, 0.5e-6, price.OutputPricePerToken)
	}
	require.Equal(t, 1.4e-6, service.GetFallbackPricing("glm-5.3").InputPricePerToken)
}
