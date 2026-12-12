package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGPT63RolloutSettings(t *testing.T) {
	resetViperWithJWTSecret(t)
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.Gateway.OpenAICodexSubscriptionBilling)
	require.False(t, cfg.Gateway.OpenAIGPT63StrictReasoning)
	t.Setenv("GATEWAY_OPENAI_CODEX_SUBSCRIPTION_BILLING", "true")
	t.Setenv("GATEWAY_OPENAI_GPT63_STRICT_REASONING", "true")
	cfg, err = Load()
	require.NoError(t, err)
	require.True(t, cfg.Gateway.OpenAICodexSubscriptionBilling)
	require.True(t, cfg.Gateway.OpenAIGPT63StrictReasoning)
}
