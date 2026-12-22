package claude

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClaude55ProviderAndTierIDs(t *testing.T) {
	for _, family := range []string{"opus", "sonnet", "haiku"} {
		for _, id := range []string{"claude-" + family + "-5-5", "anthropic/claude-" + family + "-5.5", "us.anthropic.claude-" + family + "-5-5-20261007-v1:0", "claude-" + family + "-5-5-high"} {
			fn := IsOpus55
			if family == "sonnet" {
				fn = IsSonnet55
			}
			if family == "haiku" {
				fn = IsHaiku55
			}
			require.True(t, fn(id), id)
			require.Equal(t, []string{"low", "medium", "high", "xhigh", "max"}, EffortLevelsForModel(id))
		}
	}
	require.False(t, IsOpus55("claude-opus-5-50"))
	require.False(t, IsOpus55("claude-opus-5"))
}

func TestClaude56CatalogAndPolicyBoundaries(t *testing.T) {
	for model, label := range map[string]string{Opus56: "Claude Opus 5.6", Sonnet56: "Claude Sonnet 5.6"} {
		require.Contains(t, DefaultModels, Model{ID: model, Type: "model", DisplayName: label, CreatedAt: "2026-12-21T00:00:00Z"})
		for _, alias := range []string{model, "anthropic/" + model[:len(model)-2] + ".6", "global.anthropic." + model,
			"us-gov.anthropic." + model, "models/" + model + "-thinking", model + "-20261221", model + "@20261221",
			"anthropic/" + model[:len(model)-2] + ".6@20261221-high", model + "-v1:0"} {
			require.Equal(t, model, SignedThinkingModelID(alias), alias)
			require.True(t, RejectsTemperature(alias), alias)
			require.Equal(t, []string{"low", "medium", "high", "xhigh", "max"}, EffortLevelsForModel(alias), alias)
		}
		for _, suffix := range []string{"0", "-preview", "@latest", "@2026122x", "@2026122"} {
			require.Empty(t, SignedThinkingModelID(model+suffix))
			require.False(t, RejectsTemperature(model+suffix))
		}
	}
}
