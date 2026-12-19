package gateway

import (
	"strings"
	"testing"
)

func BenchmarkResponsesReplay(b *testing.B) {
	large := strings.Repeat("a", 256<<10)
	for _, tc := range []struct{ name, effort string }{{"fixed", "high"}, {"persistent", "disabled"}} {
		body := []byte(`{"model":"gpt-6.3-astra","reasoning":{"effort":"` + tc.effort + `"},"input":"` + large + `"}`)
		b.Run("usage/"+tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				extractOpenAIReasoningEffortFromBody(body, "gpt-6.3-astra")
			}
		})
	}
	for _, kind := range []string{"function_call", "video_read_call"} {
		item := map[string]any{"type": kind, "id": "fc_123", "call_id": "call_x", "name": "f", "video_id": "clip"}
		input := []any{item, map[string]any{"type": kind + "_output", "call_id": "call_x", "output": large}}
		b.Run("filter/"+kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				filterCodexInput(input, true)
			}
		})
		event := []byte(`{"response":{"output":[{"type":"reasoning","id":"rs_1","encrypted_content":"` + large + `"},{"type":"` + kind + `","id":"fc_123","call_id":"call_x","video_id":"clip"}]}}`)
		b.Run("collector/"+kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var collector openAIWSToolCallReplayCollector
				collector.AddEvent("response.completed", event)
				collector.Items()
				collector.AllItems()
			}
		})
	}
}
