package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/stretchr/testify/require"
)

func TestConvertedSSEMatchesEventJSON(t *testing.T) {
	checkResponse := func(event ResponsesStreamEvent) {
		t.Helper()
		data, err := jsonx.Marshal(event)
		require.NoError(t, err)
		frame, err := ResponsesEventToSSE(event)
		require.NoError(t, err)
		require.Equal(t, "event: "+event.Type+"\ndata: "+string(data)+"\n\n", frame)
	}

	responses := NewAnthropicEventToResponsesState()
	for _, payload := range benchmarkAnthropicStreamPayloads(t) {
		var in AnthropicStreamEvent
		require.NoError(t, jsonx.Unmarshal(payload, &in))
		for _, event := range AnthropicEventToResponsesEvents(&in, responses) {
			checkResponse(event)
		}
	}
	for _, typ := range []string{
		"response.output_text.delta", "response.reasoning_summary_text.done",
		"response.function_call_arguments.delta", "response.custom_tool_call_input.done",
		"response.failed", "unknown.event",
	} {
		checkResponse(ResponsesStreamEvent{Type: typ})
		const escaped = "你好🙂\n<>&\u2028\xff\"\"\\"
		checkResponse(ResponsesStreamEvent{Type: typ, Delta: escaped, Text: escaped, Input: escaped, ItemID: escaped})
	}

	anthropic := NewResponsesEventToAnthropicState()
	for _, payload := range benchmarkResponsesStreamPayloads(t) {
		var in ResponsesStreamEvent
		require.NoError(t, jsonx.Unmarshal(payload, &in))
		for _, event := range ResponsesEventToAnthropicEvents(&in, anthropic) {
			data, err := jsonx.Marshal(event)
			require.NoError(t, err)
			frame, err := ResponsesAnthropicEventToSSE(event)
			require.NoError(t, err)
			require.Equal(t, "event: "+event.Type+"\ndata: "+string(data)+"\n\n", frame)
		}
	}
}

func TestConvertedSSEInvalidNestedJSONProducesNoFrame(t *testing.T) {
	frame, err := ResponsesEventToSSE(ResponsesStreamEvent{
		Type:  "response.completed",
		Usage: &ResponsesUsage{ServerSideToolUsageDetails: json.RawMessage("{")},
	})
	require.Error(t, err)
	require.Empty(t, frame)

	frame, err = ResponsesAnthropicEventToSSE(AnthropicStreamEvent{
		Type:         "content_block_start",
		ContentBlock: &AnthropicContentBlock{Type: "tool_use", Input: json.RawMessage("{")},
	})
	require.Error(t, err)
	require.Empty(t, frame)
}
