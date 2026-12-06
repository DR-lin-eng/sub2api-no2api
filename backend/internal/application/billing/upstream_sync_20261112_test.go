package billing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestClaude52PriceCardAliasesAndCacheTTLs(t *testing.T) {
	for _, model := range []string{"claude-fable-5-2", "claude-mythos-5-2", "anthropic/claude-fable-5-2-high", "us.anthropic.claude-mythos-5-2-v1:0"} {
		billing := NewBillingService(&config.Config{}, nil)
		cost, err := billing.CalculateCost(model, domain.UsageTokens{InputTokens: 100, OutputTokens: 50, CacheCreationTokens: 60, CacheCreation5mTokens: 20, CacheCreation1hTokens: 40, CacheReadTokens: 80}, 1)
		require.NoError(t, err, model)
		require.InDelta(t, 100*8e-6+50*40e-6+20*10e-6+40*16e-6+80*.2e-6, cost.TotalCost, 1e-12, model)
	}
	dynamic := &PricingService{pricingData: map[string]*LiteLLMModelPricing{"claude-fable-5-2": {InputCostPerToken: 0.123}}}
	p, err := NewBillingService(&config.Config{}, dynamic).GetModelPricing("claude-fable-5-2")
	require.NoError(t, err)
	require.Equal(t, 0.123, p.InputPricePerToken)
	require.Nil(t, (&PricingService{}).GetModelPricing("claude-fable-5-20"), "do not match another minor version")
}

type mismatchedCatalogRemote struct{ solCatalogRemote }

func (*mismatchedCatalogRemote) FetchHashText(context.Context, string) (string, error) {
	return "out-of-sync", nil
}

func TestPricingHashMismatchKeepsDownloadedBodyAsSyncAnchor(t *testing.T) {
	remote := &mismatchedCatalogRemote{solCatalogRemote{body: []byte(`{"fixture":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002}}`)}}
	svc := NewPricingService(&config.Config{Pricing: config.PricingConfig{RemoteURL: "https://fixture.test/prices", HashURL: "https://fixture.test/hash", DataDir: t.TempDir()}}, remote)
	require.NoError(t, svc.downloadPricingData())
	sum := sha256.Sum256(remote.body)
	require.Equal(t, hex.EncodeToString(sum[:]), svc.localHash)
}
