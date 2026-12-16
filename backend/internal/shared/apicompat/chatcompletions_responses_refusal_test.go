package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChatCompletionsResponseToResponsesPreservesRefusalAndFilterReason(t *testing.T) {
	response := &ChatCompletionsResponse{Model: "model", Choices: []ChatChoice{{
		Message:      ChatMessage{Role: "assistant", Content: json.RawMessage(`""`), Refusal: "Cannot help with that request."},
		FinishReason: "content_filter",
	}}}
	got := ChatCompletionsResponseToResponses(response, "model", nil, false, nil)
	require.Equal(t, "incomplete", got.Status)
	require.Equal(t, "content_filter", got.IncompleteDetails.Reason)
	require.Len(t, got.Output, 1)
	require.Len(t, got.Output[0].Content, 1)
	require.Equal(t, "refusal", got.Output[0].Content[0].Type)
	require.Equal(t, "Cannot help with that request.", got.Output[0].Content[0].Refusal)
}

func TestChatCompletionsRefusalStreamLifecycle(t *testing.T) {
	state := NewChatCompletionsToResponsesStreamState("model")
	refusal := "Cannot help with that request."
	finish := "content_filter"
	chunk := &ChatCompletionsChunk{Choices: []ChatChunkChoice{{Delta: ChatDelta{Refusal: &refusal}, FinishReason: &finish}}}
	events := ChatCompletionsChunkToResponsesEvents(chunk, state)
	events = append(events, FinalizeChatCompletionsResponsesStream(state)...)
	require.Contains(t, eventTypes(events), "response.refusal.delta")
	require.Contains(t, eventTypes(events), "response.refusal.done")
	require.Contains(t, eventTypes(events), "response.incomplete")
	var refusalDelta, refusalDone, incomplete bool
	for _, event := range events {
		switch event.Type {
		case "response.refusal.delta":
			refusalDelta = true
			require.Equal(t, refusal, event.Delta)
		case "response.refusal.done":
			refusalDone = true
			require.Equal(t, refusal, event.Refusal)
		case "response.incomplete":
			incomplete = true
			require.Equal(t, "content_filter", event.Response.IncompleteDetails.Reason)
			require.Len(t, event.Response.Output, 1)
			require.Equal(t, "refusal", event.Response.Output[0].Content[0].Type)
		}
	}
	require.True(t, refusalDelta)
	require.True(t, refusalDone)
	require.True(t, incomplete)
}

func eventTypes(events []ResponsesStreamEvent) []string {
	result := make([]string, 0, len(events))
	for _, event := range events {
		result = append(result, event.Type)
	}
	return result
}
