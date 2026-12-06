package gateway

import (
	"fmt"
	"strings"
	"testing"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/stretchr/testify/require"
)

func TestOpenAIWSBridgeHistoryBudgetAcrossConnections(t *testing.T) {
	var sessions [9]openAIWSBridgeHistoryBudget
	for i := range sessions {
		t.Cleanup(sessions[i].reset)
		if i == 8 {
			require.False(t, sessions[i].reserve(1))
			break
		}
		require.True(t, sessions[i].reserve(openAIWSBridgeHistoryLimit))
		require.False(t, sessions[i].reserve(1))
	}
	sessions[0].reset()
	require.True(t, sessions[8].reserveInput([]byte(`{"input":[{"type":"message"}]}`)))
}

func TestOpenAIWSBridgeReplayCollectorRejectsTruncatedHistory(t *testing.T) {
	var budget openAIWSBridgeHistoryBudget
	t.Cleanup(budget.reset)
	collector := &openAIWSToolCallReplayCollector{budget: &budget}
	call := []byte(`{"item":{"type":"function_call","id":"call","arguments":"{}"}}`)
	collector.AddEvent("response.output_item.done", call)
	initial := budget.bytes
	collector.AddEvent("response.output_item.done", call)
	require.Equal(t, initial, budget.bytes)
	for i := 0; i < openaiws.OpenAIWSAccountFailoverReplayMaxItems; i++ {
		event := fmt.Appendf(nil, `{"item":{"type":"message","id":"msg_%d"}}`, i)
		collector.AddEvent("response.output_item.done", event)
	}
	require.True(t, collector.allTruncated)
	require.Empty(t, collector.AllItems())
	require.Len(t, collector.Items(), 1)
	require.True(t, budget.reserve(openAIWSBridgeHistoryLimit-budget.bytes-1))
	collector.AddEvent("response.output_item.done", []byte(strings.ReplaceAll(string(call), `"call"`, `"second"`)))
	require.True(t, collector.toolOverflow)
	require.Empty(t, collector.Items())
}
