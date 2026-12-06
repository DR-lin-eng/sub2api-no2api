//go:build unit

package gateway

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestLegacyGeminiMarginalLongContextIsOptIn(t *testing.T) {
	t.Parallel()
	input := &RecordUsageLongContextInput{LongContextThreshold: 200000, LongContextMultiplier: 2}
	require.Nil(t, (&GatewayService{cfg: &config.Config{}}).legacyLongContextOpts(input))

	cfg := &config.Config{}
	cfg.Pricing.GeminiLegacyMarginalLongContext = true
	opts := (&GatewayService{cfg: cfg}).legacyLongContextOpts(input)
	require.NotNil(t, opts)
	require.Equal(t, 200000, opts.LongContextThreshold)
}
