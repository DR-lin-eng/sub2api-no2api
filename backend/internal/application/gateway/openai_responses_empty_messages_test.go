package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func emptyMessageItem(id, text string) map[string]any {
	return map[string]any{"type": "message", "role": "assistant", "id": id, "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}, "logprobs": []any{}}}}
}

func emptyMessageEvent(t testing.TB, typ string, index int, fields map[string]any) []byte {
	t.Helper()
	m := map[string]any{"type": typ}
	if index >= 0 {
		m["output_index"] = index
	}
	for k, v := range fields {
		m[k] = v
	}
	b, err := json.Marshal(m)
	require.NoError(t, err)
	return b
}

func emptyMessageFixture(t testing.TB, text string) [][]byte {
	t.Helper()
	blank := emptyMessageItem("msg_blank", text)
	added := emptyMessageItem("msg_blank", "")
	added["status"] = "in_progress"
	added["content"] = []any{}
	reasoning := map[string]any{"type": "reasoning", "id": "rs_opaque", "summary": []any{}, "content": []any{}, "encrypted_content": "opaque-reasoning-preserved"}
	tool := map[string]any{"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": "exec", "arguments": "{\"command\":\"printf 'a\\nb'\"}"}
	visible := emptyMessageItem("msg_visible", "line one\n\n  line two")
	events := [][]byte{
		emptyMessageEvent(t, "response.created", -1, map[string]any{"response": map[string]any{"id": "resp_1"}}),
		emptyMessageEvent(t, "response.output_item.added", 0, map[string]any{"item": added}),
		emptyMessageEvent(t, "response.content_part.added", 0, map[string]any{"item_id": "msg_blank", "content_index": 0, "part": map[string]any{"type": "output_text", "text": ""}}),
		emptyMessageEvent(t, "response.output_text.delta", 0, map[string]any{"item_id": "msg_blank", "delta": text}),
		emptyMessageEvent(t, "response.output_text.done", 0, map[string]any{"item_id": "msg_blank", "text": text}),
		emptyMessageEvent(t, "response.content_part.done", 0, map[string]any{"item_id": "msg_blank", "content_index": 0, "part": map[string]any{"type": "output_text", "text": text}}),
		emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{"item": blank}),
		emptyMessageEvent(t, "response.output_item.added", 1, map[string]any{"item": reasoning}),
		emptyMessageEvent(t, "response.output_item.done", 1, map[string]any{"item": reasoning}),
		emptyMessageEvent(t, "response.output_item.added", 2, map[string]any{"item": tool}),
		emptyMessageEvent(t, "response.output_item.done", 2, map[string]any{"item": tool}),
		emptyMessageEvent(t, "response.output_item.added", 3, map[string]any{"item": visible}),
		emptyMessageEvent(t, "response.output_item.done", 3, map[string]any{"item": visible}),
		emptyMessageEvent(t, "response.completed", -1, map[string]any{"response": map[string]any{"id": "resp_1", "object": "response", "status": "completed", "output": []any{blank, reasoning, tool, visible}, "usage": map[string]any{"input_tokens": 7, "output_tokens": 19, "output_tokens_details": map[string]any{"reasoning_tokens": 9}}}}),
	}
	for i, e := range events {
		var m map[string]any
		require.NoError(t, json.Unmarshal(e, &m))
		m["sequence_number"] = i
		var err error
		events[i], err = json.Marshal(m)
		require.NoError(t, err)
	}
	return events
}

func collectMessageProjection(t testing.TB, events [][]byte, finish bool) [][]byte {
	t.Helper()
	var p openAIResponsesMessageProjection
	var output [][]byte
	emit := func(ev openAIResponsesDeliveryEvent) error {
		output = append(output, append([]byte(nil), ev.data...))
		return nil
	}
	for _, e := range events {
		require.NoError(t, p.Accept(openAIResponsesDeliveryEvent{data: e}, emit))
	}
	if finish {
		require.NoError(t, p.Finish(emit))
	}
	return output
}

func TestResponsesMessageProjectionRemovesCompleteWhitespaceMessages(t *testing.T) {
	for _, text := range []string{" ", "\n\r\n\t  ", "\u2003\u3000"} {
		t.Run(fmt.Sprintf("%q", text), func(t *testing.T) {
			output := collectMessageProjection(t, emptyMessageFixture(t, text), true)
			require.Len(t, output, 8)
			for i, e := range output {
				require.Equal(t, int64(i), gjson.GetBytes(e, "sequence_number").Int())
				require.NotContains(t, string(e), "msg_blank")
				if gjson.GetBytes(e, "item.type").Str == "reasoning" {
					require.Equal(t, int64(0), gjson.GetBytes(e, "output_index").Int())
					require.Equal(t, "opaque-reasoning-preserved", gjson.GetBytes(e, "item.encrypted_content").Str)
				}
				if gjson.GetBytes(e, "item.type").Str == "function_call" {
					require.Equal(t, int64(1), gjson.GetBytes(e, "output_index").Int())
				}
				if gjson.GetBytes(e, "item.id").Str == "msg_visible" {
					require.Equal(t, int64(2), gjson.GetBytes(e, "output_index").Int())
				}
			}
			terminal := output[len(output)-1]
			require.Len(t, gjson.GetBytes(terminal, "response.output").Array(), 3)
			require.Equal(t, int64(19), gjson.GetBytes(terminal, "response.usage.output_tokens").Int())
			require.Equal(t, int64(9), gjson.GetBytes(terminal, "response.usage.output_tokens_details.reasoning_tokens").Int())
		})
	}
}

func TestResponsesMessageProjectionPreservesLeadingWhitespace(t *testing.T) {
	var p openAIResponsesMessageProjection
	var output [][]byte
	emit := func(e openAIResponsesDeliveryEvent) error {
		output = append(output, append([]byte(nil), e.data...))
		return nil
	}
	added := emptyMessageEvent(t, "response.output_item.added", 0, map[string]any{"item": emptyMessageItem("msg_1", "")})
	white := emptyMessageEvent(t, "response.output_text.delta", 0, map[string]any{"item_id": "msg_1", "delta": "\n\n  "})
	visible := emptyMessageEvent(t, "response.output_text.delta", 0, map[string]any{"item_id": "msg_1", "delta": "hello\n\nworld"})
	for _, e := range [][]byte{added, white} {
		require.NoError(t, p.Accept(openAIResponsesDeliveryEvent{data: e}, emit))
	}
	require.Empty(t, output, "invisible prelude must not allocate a client message")
	require.NoError(t, p.Accept(openAIResponsesDeliveryEvent{data: visible}, emit))
	require.Equal(t, [][]byte{added, white, visible}, output, "release exact original deltas at the first visible text")
}

func TestResponsesMessageProjectionCanResolveWhitespaceDeltasWithoutAddedEvent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delta string
		want  int
	}{
		{"all-whitespace", " \n\t", 0},
		{"later-visible-text", "visible", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var p openAIResponsesMessageProjection
			var output [][]byte
			emit := func(event openAIResponsesDeliveryEvent) error {
				output = append(output, bytes.Clone(event.data))
				return nil
			}
			white := emptyMessageEvent(t, "response.output_text.delta", 0, map[string]any{"item_id": "msg_1", "delta": " \n"})
			last := emptyMessageEvent(t, "response.output_text.delta", 0, map[string]any{"item_id": "msg_1", "delta": tc.delta})
			done := emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{"item": emptyMessageItem("msg_1", " \n\t")})
			for _, event := range [][]byte{white, last, done} {
				require.NoError(t, p.Accept(openAIResponsesDeliveryEvent{data: event}, emit))
			}
			require.NoError(t, p.Finish(emit))
			require.Len(t, output, tc.want)
			if tc.want > 0 {
				require.Equal(t, white, output[0])
				require.Equal(t, last, output[1])
				if tc.want == 3 {
					require.Equal(t, done, output[2])
				}
			}
		})
	}
}

func TestResponsesMessageProjectionPreservesUncertainOrMeaningfulMessages(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"refusal": func(m map[string]any) { m["content"] = []any{map[string]any{"type": "refusal", "refusal": ""}} },
		"annotations": func(m map[string]any) {
			m["content"] = []any{map[string]any{
				"type": "output_text", "text": " ",
				"annotations": []any{map[string]any{"type": "url_citation", "url": "https://example.com"}},
				"logprobs":    []any{},
			}}
		},
		"audio":             func(m map[string]any) { m["content"] = []any{map[string]any{"type": "output_audio", "data": "opaque"}} },
		"encrypted message": func(m map[string]any) { m["encrypted_content"] = "opaque" },
		"unknown field":     func(m map[string]any) { m["vendor_payload"] = "retain" },
		"user role":         func(m map[string]any) { m["role"] = "user" },
		"reasoning":         func(m map[string]any) { m["type"] = "reasoning"; m["encrypted_content"] = "opaque" },
	} {
		t.Run(name, func(t *testing.T) {
			item := emptyMessageItem("item_1", " ")
			mutate(item)
			e := emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{"item": item})
			require.Equal(t, [][]byte{e}, collectMessageProjection(t, [][]byte{e}, true))
		})
	}
	for _, eventType := range []string{"response.output_item.added", "response.output_item.done"} {
		item := emptyMessageItem("item_extra", " ")
		data := emptyMessageEvent(t, eventType, 0, map[string]any{"item": item, "delta": " "})
		require.Equal(t, [][]byte{data}, collectMessageProjection(t, [][]byte{data}, true), "known fields from another event family remain opaque")
	}
}

func TestResponsesMessageProjectionKeepsUnresolvedAndBoundedCandidates(t *testing.T) {
	for _, limit := range []string{"EOF", "bytes", "events", "error"} {
		t.Run(limit, func(t *testing.T) {
			events := [][]byte{emptyMessageEvent(t, "response.output_item.added", 0, map[string]any{"item": emptyMessageItem("msg_1", "")})}
			switch limit {
			case "bytes":
				events = append(events, emptyMessageEvent(t, "response.output_text.delta", 0, map[string]any{"item_id": "msg_1", "delta": strings.Repeat(" ", openAIEmptyMessageBufferBytes)}))
			case "events":
				for i := 0; i < openAIEmptyMessageBufferEvents; i++ {
					events = append(events, emptyMessageEvent(t, "response.output_text.delta", 0, map[string]any{"item_id": "msg_1", "delta": " "}))
				}
			case "error":
				events = append(events, emptyMessageEvent(t, "error", -1, map[string]any{"error": map[string]any{"code": "upstream_error"}}))
			}
			require.Equal(t, events, collectMessageProjection(t, events, true))
		})
	}
}

func TestResponsesMessageProjectionPreservesInterleavedOrdering(t *testing.T) {
	events := [][]byte{
		emptyMessageEvent(t, "response.output_item.added", 0, map[string]any{"item": emptyMessageItem("msg_a", "")}),
		emptyMessageEvent(t, "response.output_item.added", 1, map[string]any{"item": map[string]any{"type": "reasoning", "id": "rs_1", "summary": []any{}, "encrypted_content": "keep"}}),
		emptyMessageEvent(t, "response.output_item.added", 2, map[string]any{"item": emptyMessageItem("msg_b", "")}),
		emptyMessageEvent(t, "response.output_item.done", 1, map[string]any{"item": map[string]any{"type": "reasoning", "id": "rs_1", "summary": []any{}, "encrypted_content": "keep"}}),
		emptyMessageEvent(t, "response.output_item.done", 2, map[string]any{"item": emptyMessageItem("msg_b", " ")}),
		emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{"item": emptyMessageItem("msg_a", " ")}),
	}
	for i, e := range events {
		var err error
		events[i], err = sjson.SetBytes(e, "sequence_number", i)
		require.NoError(t, err)
	}
	output := collectMessageProjection(t, events, true)
	require.Len(t, output, 2)
	for i, e := range output {
		require.Equal(t, "rs_1", gjson.GetBytes(e, "item.id").Str)
		require.Zero(t, gjson.GetBytes(e, "output_index").Int())
		require.Equal(t, int64(i), gjson.GetBytes(e, "sequence_number").Int())
	}
}

func TestResponsesMessageProjectionNonStreamingJSON(t *testing.T) {
	fixture := emptyMessageFixture(t, " ")
	terminal := fixture[len(fixture)-1]
	filtered := filterOpenAIWhitespaceMessagesJSON(terminal)
	require.Len(t, gjson.GetBytes(filtered, "response.output").Array(), 3)
	require.Equal(t, gjson.GetBytes(terminal, "response.usage").Raw, gjson.GetBytes(filtered, "response.usage").Raw)
	require.Equal(t, "opaque-reasoning-preserved", gjson.GetBytes(filtered, "response.output.0.encrypted_content").Str)
	root := []byte(gjson.GetBytes(terminal, "response").Raw)
	require.Len(t, gjson.GetBytes(filterOpenAIWhitespaceMessagesJSON(root), "output").Array(), 3)
	streamRoot := emptyMessageEvent(t, "response.completed", -1, map[string]any{
		"sequence_number": 2,
		"output":          []any{json.RawMessage(gjson.GetBytes(terminal, "response.output").Array()[0].Raw)},
	})
	var projection openAIResponsesMessageProjection
	var projected [][]byte
	require.NoError(t, projection.Accept(openAIResponsesDeliveryEvent{data: streamRoot}, func(event openAIResponsesDeliveryEvent) error {
		projected = append(projected, bytes.Clone(event.data))
		return nil
	}))
	require.Len(t, projected, 1)
	require.Empty(t, gjson.GetBytes(projected[0], "output").Array())
}

func TestResponsesMessageProjectionResetsBetweenTurns(t *testing.T) {
	fixture := emptyMessageFixture(t, " ")
	events := append(append([][]byte(nil), fixture...), fixture...)
	output := collectMessageProjection(t, events, true)
	require.Len(t, output, 16)
	for turn := 0; turn < 2; turn++ {
		start := turn * 8
		for index, event := range output[start : start+8] {
			require.Equal(t, int64(index), gjson.GetBytes(event, "sequence_number").Int())
			require.NotContains(t, string(event), "msg_blank")
		}
		require.Len(t, gjson.GetBytes(output[start+7], "response.output").Array(), 3)
	}
}

func TestResponsesMessageProjectionPreservesAlreadyDeliveredItems(t *testing.T) {
	for _, tc := range []struct {
		name   string
		prefix []byte
	}{
		{"missing-added-visible", emptyMessageEvent(t, "response.output_text.delta", 0, map[string]any{"item_id": "msg_1", "delta": "visible"})},
		{"earlier-index-after-later-delivery", emptyMessageEvent(t, "response.output_item.added", 1, map[string]any{"item": emptyMessageItem("msg_later", "hello")})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			blank := emptyMessageItem("msg_1", " ")
			events := [][]byte{tc.prefix,
				emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{"item": blank}),
				emptyMessageEvent(t, "response.completed", -1, map[string]any{"response": map[string]any{"output": []any{blank}}}),
			}
			require.Equal(t, events, collectMessageProjection(t, events, true))
		})
	}
}

func TestResponsesWhitespaceMessagesDoNotCrossSemanticOutputBoundary(t *testing.T) {
	added := emptyMessageItem("msg_1", "")
	added["status"] = "in_progress"
	added["content"] = []any{}
	done := emptyMessageItem("msg_1", " \n\t")
	for name, event := range map[string][]byte{
		"added": emptyMessageEvent(t, "response.output_item.added", 0, map[string]any{"item": added}),
		"done":  emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{"item": done}),
	} {
		t.Run(name, func(t *testing.T) {
			data := string(event)
			typ := gjson.GetBytes(event, "type").Str
			require.False(t, openAIStreamDataStartsClientOutput(data, typ))
			require.False(t, openAIStreamDataStartsVisibleOutput(data, typ))
			require.True(t, openAIStreamDataSignalsOutputProgressTrimmed(data, typ), "preserve existing timeout and replay-safety boundaries")
		})
	}
	unknown := emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{"item": map[string]any{
		"type": "message", "role": "assistant", "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": " "}}, "vendor_payload": "keep",
	}})
	require.True(t, openAIStreamDataStartsClientOutput(string(unknown), gjson.GetBytes(unknown, "type").Str))
}

func TestResponsesMessageProjectionPreservesMalformedOrAmbiguousJSON(t *testing.T) {
	for _, data := range []string{
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":" "}]}`,
		`{"type":"response.output_item.done","output_index":0,"output_index":1,"item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":" "}]}}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","role":"user","content":[{"type":"output_text","text":" "}]}}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":" ","text":"visible"}]}}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","status":"incomplete","content":[{"type":"output_text","text":" "}]}}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","content":[{"type":"output_text","text":" "}]}}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","content":[{"type":"output_text"}]}}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","content":[]}}`,
	} {
		events := [][]byte{[]byte(data)}
		require.Equal(t, events, collectMessageProjection(t, events, true), data)
	}
	for _, data := range []string{
		`{"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":" "}]}],"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"visible"}]}]}`,
		`{"response":{"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":" "}]}]},"response":{"output":[]}}`,
	} {
		require.Equal(t, data, string(filterOpenAIWhitespaceMessagesJSON([]byte(data))))
	}
}

func TestResponsesMessageProjectionPreservesNewTerminalSemantics(t *testing.T) {
	fixture := emptyMessageFixture(t, " ")
	terminal, err := sjson.SetBytes(fixture[len(fixture)-1], "response.output.0.vendor_payload", "keep this information")
	require.NoError(t, err)
	fixture[len(fixture)-1] = terminal
	output := collectMessageProjection(t, fixture, true)
	require.Contains(t, string(output[len(output)-1]), "keep this information")
}

func TestResponsesMessageProjectionBoundsTrackedItems(t *testing.T) {
	var p openAIResponsesMessageProjection
	var output [][]byte
	emit := func(ev openAIResponsesDeliveryEvent) error { output = append(output, ev.data); return nil }
	for i := 0; i < openAIEmptyMessageTrackedItems+10; i++ {
		ev := emptyMessageEvent(t, "response.output_item.done", i, map[string]any{"item": emptyMessageItem(fmt.Sprintf("msg_%d", i), " ")})
		require.NoError(t, p.Accept(openAIResponsesDeliveryEvent{data: ev}, emit))
	}
	require.True(t, p.disabled)
	require.Len(t, p.dropped, openAIEmptyMessageTrackedItems)
	require.LessOrEqual(t, len(p.kept)+len(p.dropped), openAIEmptyMessageTrackedItems)
	require.Len(t, output, 10)
	for i, e := range output {
		require.Equal(t, int64(i), gjson.GetBytes(e, "output_index").Int())
	}
}

func repeatedEmptyMessageFixture(t testing.TB, count int) [][]byte {
	t.Helper()
	fixture := emptyMessageFixture(t, " ")
	events := [][]byte{fixture[0]}
	items := make([]any, 0, count+3)
	for index := 0; index < count; index++ {
		id := fmt.Sprintf("msg_blank_%d", index)
		items = append(items, emptyMessageItem(id, " "))
		for _, e := range fixture[1:7] {
			e = []byte(strings.ReplaceAll(string(e), "msg_blank", id))
			e, err := sjson.SetBytes(e, "output_index", index)
			require.NoError(t, err)
			events = append(events, e)
		}
	}
	for _, e := range fixture[7:13] {
		e, err := sjson.SetBytes(e, "output_index", gjson.GetBytes(e, "output_index").Int()+int64(count)-1)
		require.NoError(t, err)
		events = append(events, e)
	}
	for _, item := range gjson.GetBytes(fixture[13], "response.output").Array()[1:] {
		items = append(items, json.RawMessage(item.Raw))
	}
	terminal, err := sjson.SetBytes(fixture[13], "response.output", items)
	require.NoError(t, err)
	events = append(events, terminal)
	for i, e := range events {
		events[i], err = sjson.SetBytes(e, "sequence_number", i)
		require.NoError(t, err)
	}
	return events
}

func TestResponsesMessageProjectionRemoves85BlankMessages(t *testing.T) {
	events := repeatedEmptyMessageFixture(t, 85)
	require.Len(t, events, 518)
	output := collectMessageProjection(t, events, true)
	require.Len(t, output, 8)
	for i, event := range output {
		require.NotContains(t, string(event), "msg_blank")
		require.Equal(t, int64(i), gjson.GetBytes(event, "sequence_number").Int())
	}
	require.Len(t, gjson.GetBytes(output[7], "response.output").Array(), 3)
	require.Equal(t, int64(19), gjson.GetBytes(output[7], "response.usage.output_tokens").Int())
}

func BenchmarkResponsesMessageProjectionVisibleText(b *testing.B) {
	e := emptyMessageEvent(b, "response.output_text.delta", 0, map[string]any{"item_id": "msg_1", "delta": "ordinary text"})
	var p openAIResponsesMessageProjection
	emit := func(openAIResponsesDeliveryEvent) error { return nil }
	b.ReportAllocs()
	for b.Loop() {
		if err := p.Accept(openAIResponsesDeliveryEvent{data: e}, emit); err != nil {
			b.Fatal(err)
		}
	}
}
