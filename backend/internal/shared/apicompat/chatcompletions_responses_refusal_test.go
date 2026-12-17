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

func TestChatToResponsesStreamsRefusal(t *testing.T) {
	state := NewChatCompletionsToResponsesStreamState("example-model")
	first, rest, stop := "The request ", "was declined.", "content_filter"
	events := ChatCompletionsChunkToResponsesEvents(&ChatCompletionsChunk{
		Choices: []ChatChunkChoice{{Delta: ChatDelta{Refusal: &first}}},
	}, state)
	events = append(events, ChatCompletionsChunkToResponsesEvents(&ChatCompletionsChunk{
		Choices: []ChatChunkChoice{{Delta: ChatDelta{Refusal: &rest}, FinishReason: &stop}},
	}, state)...)
	events = append(events, FinalizeChatCompletionsResponsesStream(state)...)

	var types []string
	var deltas []string
	require.NotEmpty(t, events)
	terminal := events[len(events)-1]
	require.NotNil(t, terminal.Response)
	require.Len(t, terminal.Response.Output, 1)
	message := terminal.Response.Output[0]
	require.NotEmpty(t, message.ID)

	for i, event := range events {
		types = append(types, event.Type)
		require.Equal(t, i, event.SequenceNumber)
		switch event.Type {
		case "response.refusal.delta", "response.refusal.done":
			require.Equal(t, message.ID, event.ItemID)
			wire, err := json.Marshal(event)
			require.NoError(t, err)
			require.Contains(t, string(wire), `"content_index":0`)
			require.Contains(t, string(wire), `"output_index":0`)
			if event.Type == "response.refusal.delta" {
				deltas = append(deltas, event.Delta)
			} else {
				require.Contains(t, string(wire), `"refusal":"The request was declined."`)
			}
		}
	}
	require.Equal(t, []string{
		"response.created",
		"response.output_item.added",
		"response.content_part.added",
		"response.refusal.delta",
		"response.refusal.delta",
		"response.refusal.done",
		"response.content_part.done",
		"response.output_item.done",
		"response.incomplete",
	}, types)
	require.Equal(t, []string{first, rest}, deltas)
	require.NotNil(t, terminal.Response.IncompleteDetails)
	require.Equal(t, "content_filter", terminal.Response.IncompleteDetails.Reason)
	require.Equal(t, []ResponsesContentPart{{Type: "refusal", Refusal: first + rest}}, message.Content)
}
