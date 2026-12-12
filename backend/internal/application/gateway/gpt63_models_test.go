//go:build unit

package gateway

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestGPT63DoesNotAdvertiseUltrafast(t *testing.T) {
	for _, model := range []string{"gpt-6.3-astra", "openai/gpt-6.3-astra-max", "gpt-6.3-astra-healthcare"} {
		require.False(t, openAIModelSupportsUltrafast(model))
		require.JSONEq(t, `[{"id":"priority","name":"Fast","description":"Priority processing for lower latency."}]`, string(CodexManifestFallbackServiceTiers(model)))
		require.True(t, CodexManifestKnownPriorityTierModel(model))
	}
}
