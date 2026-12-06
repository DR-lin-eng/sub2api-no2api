package service

import (
	"encoding/json"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	"github.com/stretchr/testify/require"
)

func TestResponsesSessionSeedIgnoresRemindersAfterToolLoop(t *testing.T) {
	base := []byte(`{"model":"gpt-5.4","input":[{"role":"developer","content":"stable"},{"role":"user","content":"initial"}]}`)
	later := []byte(`{"model":"gpt-5.4","input":[{"role":"developer","content":"stable"},{"role":"user","content":"initial"},{"type":"function_call","call_id":"call_1","name":"read","arguments":"{}"},{"type":"function_call_output","call_id":"call_1","output":"done"},{"role":"developer","content":"dynamic reminder"}]}`)
	require.Equal(t, gatewayprotocol.DeriveOpenAIContentSessionSeed(base), gatewayprotocol.DeriveOpenAIContentSessionSeed(later))
}

func TestGeminiNonstreamThoughtsRemainUsageWithoutVisibleText(t *testing.T) {
	raw := []byte(`{"candidates":[{"content":{"parts":[{"thought":true,"text":"private summary"},{"text":"answer"}]}}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":3,"thoughtsTokenCount":7}}`)
	var response map[string]any
	require.NoError(t, json.Unmarshal(raw, &response))
	for _, images := range []bool{true, false} {
		message, usage := geminiupstream.ConvertGeminiToClaudeMessage(response, "gemini-test", raw, images)
		wire, err := json.Marshal(message)
		require.NoError(t, err)
		require.NotContains(t, string(wire), "private summary")
		require.Contains(t, string(wire), "answer")
		require.Equal(t, 10, usage.OutputTokens)
	}
}
