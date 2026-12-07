package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestOllamaDefaultCatalogHasIdentifiedPositivePricing(t *testing.T) {
	svc := NewBillingService(&config.Config{}, nil)
	for _, model := range domain.DefaultOllamaCloudModelIDs() {
		t.Run(model, func(t *testing.T) {
			require.True(t, svc.HasIdentifiedPositiveTokenPricing(model), "a model offered by the default catalog must pass the save and runtime price gates")
		})
	}
	for _, unknown := range []string{"gpt-oss:999b", "nemotron-unknown", "unknown:cloud"} {
		require.False(t, svc.HasIdentifiedPositiveTokenPricing(unknown), unknown)
	}
}
