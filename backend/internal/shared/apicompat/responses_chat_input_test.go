package apicompat

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPreparedResponsesChatInputMatchesDirectConversion(t *testing.T) {
	for _, raw := range []string{
		"", "null", "[]", ` "hello" `,
		`[{"role":"developer","content":"rules"},{"role":"user","content":"你好"}]`,
		`[{"type":"additional_tools","tools":[{"type":"custom","name":"note"}]},"hello"]`,
		`[{"type":"tool_search_call","call_id":"search_1","arguments":{"query":"lookup"}},
		  {"type":"tool_search_output","call_id":"search_1","status":"completed","tools":[{"type":"function","name":"lookup","parameters":{"type":"object"}}]}]`,
	} {
		temp := 0.5
		req := &ResponsesRequest{
			Input: json.RawMessage(raw), Instructions: "system", Model: "model", Temperature: &temp,
			Tools: []ResponsesTool{{Type: "tool_search"}}, ToolChoice: json.RawMessage(`"auto"`),
		}
		before := bytes.Clone(req.Input)
		prepared, err := PrepareResponsesChatInput(req)
		require.NoError(t, err)
		tools, err := EffectiveResponsesTools(req)
		require.NoError(t, err)
		require.Equal(t, tools, prepared.Tools)

		// Upstream model policy runs between routing and conversion.
		req.Temperature = nil
		req.Reasoning = &ResponsesReasoning{Effort: "medium"}
		got, err := prepared.ChatRequest()
		require.NoError(t, err)
		want, err := ResponsesToChatCompletionsRequest(req)
		require.NoError(t, err)
		require.Equal(t, want, got)
		require.Equal(t, "medium", got.ReasoningEffort)
		require.Nil(t, got.Temperature)
		require.Equal(t, before, []byte(req.Input))
		require.Len(t, req.Tools, 1)
	}
}

func TestResponsesChatInputPreservesValidationOrder(t *testing.T) {
	req := &ResponsesRequest{Input: json.RawMessage(`[false,{"type":"additional_tools","tools":"invalid"}]`)}
	_, err := PrepareResponsesChatInput(req)
	require.ErrorContains(t, err, "parse responses additional tools item")
	_, err = ResponsesToChatCompletionsRequest(req)
	require.ErrorContains(t, err, "parse responses input item")

	req.Input = json.RawMessage(`{"not":"an array"}`)
	prepared, err := PrepareResponsesChatInput(req)
	require.NoError(t, err)
	require.Empty(t, prepared.Tools)
	_, err = prepared.ChatRequest()
	require.ErrorContains(t, err, "parse responses input:")
}

func TestResponsesChatInputDoesNotAliasRequestOrSibling(t *testing.T) {
	req := &ResponsesRequest{Input: json.RawMessage(`[{"role":"user","content":"one"}]`)}
	original := bytes.Clone(req.Input)
	prepared, err := PrepareResponsesChatInput(req)
	require.NoError(t, err)
	first, err := prepared.ChatRequest()
	require.NoError(t, err)
	require.Len(t, first.Messages, 1)
	first.Messages[0].Content[1] = 'X'
	second, err := prepared.ChatRequest()
	require.NoError(t, err)
	require.Equal(t, `"one"`, string(second.Messages[0].Content))
	require.Equal(t, original, []byte(req.Input))
}

func TestChatToResponsesEmptyAndMixedRoles(t *testing.T) {
	for _, messages := range [][]ChatMessage{nil, {{Role: "assistant", Content: json.RawMessage("null")}}} {
		converted, err := ChatCompletionsToResponses(&ChatCompletionsRequest{Messages: messages})
		require.NoError(t, err)
		require.Equal(t, "null", string(converted.Input))
	}
	converted, err := ChatCompletionsToResponses(&ChatCompletionsRequest{Messages: []ChatMessage{
		{Role: "developer", Content: json.RawMessage(`"rules"`)},
		{Role: "other", Content: json.RawMessage(`"hello"`)},
		{Role: "function", Name: "legacy", Content: json.RawMessage("null")},
	}})
	require.NoError(t, err)
	require.JSONEq(t, `[
		{"type":"message","role":"developer","content":"rules"},
		{"type":"message","role":"user","content":"hello"},
		{"type":"function_call_output","call_id":"legacy","output":"(empty)"}
	]`, string(converted.Input))
}
