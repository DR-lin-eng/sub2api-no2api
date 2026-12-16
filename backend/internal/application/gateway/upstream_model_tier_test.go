//go:build unit

package gateway

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/stretchr/testify/require"
)

func TestGeminiThinkingTierSuffixNormalizationAndAudit(t *testing.T) {
	for _, suffix := range []string{"minimal", "low", "medium", "high", "xhigh", "max", "tiered"} {
		base, ok := protocol.TrimGeminiThinkingTierSuffix("gemini-4-neon-" + suffix)
		require.True(t, ok)
		require.Equal(t, "gemini-4-neon", base)
		mismatch := UpstreamModelMismatch("models/gemini-4-neon-"+suffix, "models/gemini-4-neon")
		require.NotNil(t, mismatch)
		require.False(t, *mismatch)
	}
	for _, model := range []string{"gemini", "gemini-4-neon"} {
		_, ok := protocol.TrimGeminiThinkingTierSuffix(model)
		require.False(t, ok)
	}
	for _, pair := range [][2]string{
		{"gemini-4-neon-high", "gemini-4-neon-low"},
		{"gemini-4-neon-high", "gemini-4-flash"},
		{"gemini-4-neon", "gemini-4-neon-high"},
	} {
		mismatch := UpstreamModelMismatch(pair[0], pair[1])
		require.NotNil(t, mismatch)
		require.True(t, *mismatch)
	}
}
