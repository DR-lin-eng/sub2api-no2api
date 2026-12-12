package domain

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestGPT63KnownAliasesPreserveHealthcareConfiguration(t *testing.T) {
	for _, model := range []string{"gpt-6.3-astra", "gpt-6.3-astra-healthcare"} {
		for _, alias := range []string{model, "openai/" + model + "-max", model + "-2026-12-11", model + "-openai-compact"} {
			require.Equal(t, model, NormalizeKnownOpenAICodexModel(alias))
			require.True(t, IsOpenAIGPT63Model(alias))
			require.True(t, IsOpenAIGPT6Model(alias))
			require.False(t, IsOpenAIGPT62Model(alias))
		}
		require.Equal(t, model, NormalizeOpenAIModelForUpstream(&Account{Type: AccountTypeOAuth}, model))
	}
	for _, model := range []string{"gpt-6.3-sol", "gpt-6.3-astra-other", "gpt-6.3-astra-healthcare-other"} {
		require.Empty(t, NormalizeKnownOpenAICodexModel(model))
		require.False(t, IsOpenAIGPT63Model(model))
	}
}
