package protocol

import (
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"testing"
)

func TestLegacyResponsesPreservesToolsNumbersAndNativeInput(t *testing.T) {
	body := []byte(`{"model":"alias","previous_response_id":"old","messages":[{"role":"system","content":"system"},{"role":"assistant","content":"answer","reasoning_content":"private"},{"role":"user","content":"next"}],"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object","properties":{"large":{"const":9007199254740993}}}}}],"tool_choice":{"type":"function","function":{"name":"lookup"}},"reasoning_effort":"high","service_tier":"priority","max_tokens":100,"nonce":9007199254740993}`)
	got, changed, err := NormalizeLegacyResponsesIngress(nil, body, "claude-sonnet-5-6")
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "9007199254740993", gjson.GetBytes(got, "nonce").Raw)
	require.Equal(t, "9007199254740993", gjson.GetBytes(got, "tools.0.parameters.properties.large.const").Raw)
	require.Equal(t, "lookup", gjson.GetBytes(got, "tools.0.name").Str)
	require.Equal(t, "lookup", gjson.GetBytes(got, "tool_choice.name").Str)
	require.Equal(t, "high", gjson.GetBytes(got, "reasoning.effort").Str)
	require.Equal(t, "priority", gjson.GetBytes(got, "service_tier").Str)
	require.False(t, gjson.GetBytes(got, "previous_response_id").Exists())
	require.NotContains(t, string(got), "private")
	for _, field := range []string{"messages", "max_tokens", "reasoning_effort"} {
		require.False(t, gjson.GetBytes(got, field).Exists())
	}
	native := []byte(`{"model":"alias","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"native","n":9007199254740993}]}],"previous_response_id":"keep","messages":[{"role":"user","content":"legacy"}],"instructions":"keep"}`)
	got, changed, err = NormalizeLegacyResponsesIngress(nil, native, "claude-sonnet-5-6")
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, gjson.GetBytes(native, "input").Raw, gjson.GetBytes(got, "input").Raw)
	require.Equal(t, "keep", gjson.GetBytes(got, "previous_response_id").Str)
	require.Equal(t, "keep", gjson.GetBytes(got, "instructions").Str)
}
