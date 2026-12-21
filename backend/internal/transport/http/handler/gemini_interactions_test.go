package handler

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInteractionIdentityAndValidation(t *testing.T) {
	body := []byte(`{"model":"models/gemini-nano-banana-3","stream":true,"input":"hello"}`)
	got, err := parseGeminiInteraction(body)
	require.NoError(t, err)
	require.Equal(t, "gemini-nano-banana-3", got)
	require.NotEqual(t, buildGeminiInteractionSessionKey(1, got, body), buildGeminiInteractionSessionKey(2, got, body))
	require.Equal(t, geminiInteractionStickyKey(1, "int_123"), buildGeminiInteractionSessionKey(1, got, []byte(`{"input":"other","previous_interaction_id":"int_123"}`)))
	for _, invalid := range []string{`{}`, `{"model":"../unsafe"}`, `{"model":"test","stream":"true"}`, `{"model":"test","stream":false,"stream":true}`} {
		_, err := parseGeminiInteraction([]byte(invalid))
		require.Error(t, err)
	}
}
