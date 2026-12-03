package apicompat

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

// Protocol conversion hot-path benchmarks: each iteration decodes the client
// wire body, converts it, and encodes the upstream/client wire body, the same
// JSON work the gateway does per request or per streamed event.

var benchmarkProtocolSink int

func benchmarkProtocolSchema(i int) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"path":{"type":"string","description":"Absolute path of file %d"},"offset":{"type":"integer","minimum":0},"limit":{"type":"integer"},"flags":{"type":"array","items":{"type":"string","enum":["a","b","c"]}}},"required":["path"],"additionalProperties":false}`, i))
}

func benchmarkProtocolText(n int) string {
	return strings.Repeat("func handler(w http.ResponseWriter, r *http.Request) { // 中文注释 \"quoted\" \\ path\n", n)
}

func benchmarkAnthropicRequestBody(tb testing.TB) []byte {
	tb.Helper()
	tools := make([]map[string]any, 0, 24)
	for i := range 24 {
		tools = append(tools, map[string]any{"name": fmt.Sprintf("tool_%d", i), "description": benchmarkProtocolText(2), "input_schema": benchmarkProtocolSchema(i)})
	}
	messages := make([]map[string]any, 0, 80)
	for i := range 40 {
		toolID := fmt.Sprintf("toolu_%04d", i)
		messages = append(messages,
			map[string]any{"role": "assistant", "content": []map[string]any{
				{"type": "thinking", "thinking": benchmarkProtocolText(3), "signature": strings.Repeat("c2ln", 64)},
				{"type": "text", "text": benchmarkProtocolText(2)},
				{"type": "tool_use", "id": toolID, "name": "tool_1", "input": map[string]any{"path": "/src/main.go", "offset": i, "flags": []string{"a", "b"}}},
			}},
			map[string]any{"role": "user", "content": []map[string]any{
				{"type": "tool_result", "tool_use_id": toolID, "content": benchmarkProtocolText(20)},
				{"type": "text", "text": "continue", "cache_control": map[string]any{"type": "ephemeral"}},
			}},
		)
	}
	body, err := jsonx.Marshal(map[string]any{
		"model":      "claude-sonnet-4-6",
		"max_tokens": 32000,
		"stream":     true,
		"system":     []map[string]any{{"type": "text", "text": benchmarkProtocolText(60), "cache_control": map[string]any{"type": "ephemeral"}}},
		"messages":   append([]map[string]any{{"role": "user", "content": benchmarkProtocolText(10)}}, messages...),
		"tools":      tools,
		"thinking":   map[string]any{"type": "enabled", "budget_tokens": 16000},
		"metadata":   map[string]any{"user_id": "user_abc_account__session_123"},
	})
	if err != nil {
		tb.Fatal(err)
	}
	return body
}

func benchmarkChatRequestBody(tb testing.TB) []byte {
	tb.Helper()
	tools := make([]map[string]any, 0, 24)
	for i := range 24 {
		tools = append(tools, map[string]any{"type": "function", "function": map[string]any{"name": fmt.Sprintf("tool_%d", i), "description": benchmarkProtocolText(2), "parameters": benchmarkProtocolSchema(i)}})
	}
	messages := []map[string]any{{"role": "system", "content": benchmarkProtocolText(60)}, {"role": "user", "content": benchmarkProtocolText(10)}}
	for i := range 40 {
		callID := fmt.Sprintf("call_%04d", i)
		messages = append(messages,
			map[string]any{"role": "assistant", "content": benchmarkProtocolText(2), "tool_calls": []map[string]any{{"id": callID, "type": "function", "function": map[string]any{"name": "tool_1", "arguments": fmt.Sprintf(`{"path":"/src/main.go","offset":%d}`, i)}}}},
			map[string]any{"role": "tool", "tool_call_id": callID, "content": benchmarkProtocolText(20)},
			map[string]any{"role": "user", "content": []map[string]any{{"type": "text", "text": "continue"}}},
		)
	}
	body, err := jsonx.Marshal(map[string]any{"model": "gpt-5.1", "stream": true, "stream_options": map[string]any{"include_usage": true}, "messages": messages, "tools": tools, "reasoning_effort": "high"})
	if err != nil {
		tb.Fatal(err)
	}
	return body
}

// benchmarkResponsesStreamPayloads is a reasoning + text + tool call stream as
// emitted by the OpenAI Responses API, one JSON payload per SSE data line.
func benchmarkResponsesStreamPayloads(tb testing.TB) [][]byte {
	tb.Helper()
	seq := 0
	var out [][]byte
	add := func(v map[string]any) {
		v["sequence_number"] = seq
		seq++
		b, err := jsonx.Marshal(v)
		if err != nil {
			tb.Fatal(err)
		}
		out = append(out, b)
	}
	resp := map[string]any{"id": "resp_bench", "object": "response", "model": "gpt-5.1", "status": "in_progress", "output": []any{}}
	add(map[string]any{"type": "response.created", "response": resp})
	add(map[string]any{"type": "response.output_item.added", "output_index": 0, "item": map[string]any{"type": "reasoning", "id": "rs_1", "summary": []any{}}})
	add(map[string]any{"type": "response.reasoning_summary_part.added", "item_id": "rs_1", "output_index": 0, "summary_index": 0, "part": map[string]any{"type": "summary_text", "text": ""}})
	for range 80 {
		add(map[string]any{"type": "response.reasoning_summary_text.delta", "item_id": "rs_1", "output_index": 0, "summary_index": 0, "delta": "Thinking about 文件 step "})
	}
	add(map[string]any{"type": "response.output_item.done", "output_index": 0, "item": map[string]any{"type": "reasoning", "id": "rs_1", "summary": []any{map[string]any{"type": "summary_text", "text": "summary"}}, "encrypted_content": strings.Repeat("ZW5j", 256)}})
	add(map[string]any{"type": "response.output_item.added", "output_index": 1, "item": map[string]any{"type": "message", "id": "msg_1", "role": "assistant", "status": "in_progress", "content": []any{}}})
	add(map[string]any{"type": "response.content_part.added", "item_id": "msg_1", "output_index": 1, "content_index": 0, "part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}}})
	for range 300 {
		add(map[string]any{"type": "response.output_text.delta", "item_id": "msg_1", "output_index": 1, "content_index": 0, "delta": "Hello 世界, here is \"code\"\n", "logprobs": []any{}})
	}
	add(map[string]any{"type": "response.output_text.done", "item_id": "msg_1", "output_index": 1, "content_index": 0, "text": benchmarkProtocolText(4)})
	add(map[string]any{"type": "response.output_item.done", "output_index": 1, "item": map[string]any{"type": "message", "id": "msg_1", "role": "assistant", "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": benchmarkProtocolText(4), "annotations": []any{}}}}})
	add(map[string]any{"type": "response.output_item.added", "output_index": 2, "item": map[string]any{"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": "tool_1", "arguments": "", "status": "in_progress"}})
	for range 60 {
		add(map[string]any{"type": "response.function_call_arguments.delta", "item_id": "fc_1", "output_index": 2, "delta": `{\"path\":\"/a`})
	}
	add(map[string]any{"type": "response.function_call_arguments.done", "item_id": "fc_1", "output_index": 2, "arguments": `{"path":"/a/b.go"}`})
	add(map[string]any{"type": "response.output_item.done", "output_index": 2, "item": map[string]any{"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": "tool_1", "arguments": `{"path":"/a/b.go"}`, "status": "completed"}})
	done := map[string]any{"id": "resp_bench", "object": "response", "model": "gpt-5.1", "status": "completed",
		"output": []any{
			map[string]any{"type": "reasoning", "id": "rs_1", "summary": []any{map[string]any{"type": "summary_text", "text": "summary"}}},
			map[string]any{"type": "message", "id": "msg_1", "role": "assistant", "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": benchmarkProtocolText(4), "annotations": []any{}}}},
			map[string]any{"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": "tool_1", "arguments": `{"path":"/a/b.go"}`, "status": "completed"},
		},
		"usage": map[string]any{"input_tokens": 52000, "input_tokens_details": map[string]any{"cached_tokens": 48000}, "output_tokens": 900, "output_tokens_details": map[string]any{"reasoning_tokens": 300}, "total_tokens": 52900}}
	add(map[string]any{"type": "response.completed", "response": done})
	return out
}

func benchmarkAnthropicStreamPayloads(tb testing.TB) [][]byte {
	tb.Helper()
	var out [][]byte
	add := func(s string) { out = append(out, []byte(s)) }
	add(`{"type":"message_start","message":{"id":"msg_bench","type":"message","role":"assistant","model":"claude-sonnet-4-6","content":[],"stop_reason":null,"usage":{"input_tokens":52000,"cache_read_input_tokens":48000,"cache_creation_input_tokens":0,"output_tokens":1}}}`)
	add(`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`)
	for range 80 {
		add(`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Thinking about 文件 step "}}`)
	}
	add(`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"` + strings.Repeat("c2ln", 64) + `"}}`)
	add(`{"type":"content_block_stop","index":0}`)
	add(`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`)
	for range 300 {
		add(`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Hello 世界, here is \"code\"\n"}}`)
	}
	add(`{"type":"content_block_stop","index":1}`)
	add(`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"tool_1","input":{}}}`)
	for range 60 {
		add(`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"path\":\"/a"}}`)
	}
	add(`{"type":"content_block_stop","index":2}`)
	add(`{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":900}}`)
	add(`{"type":"message_stop"}`)
	return out
}

func BenchmarkProtocolAnthropicToResponsesRequest(b *testing.B) {
	body := benchmarkAnthropicRequestBody(b)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for range b.N {
		var req AnthropicRequest
		if err := jsonx.Unmarshal(body, &req); err != nil {
			b.Fatal(err)
		}
		converted, err := AnthropicToResponses(&req)
		if err != nil {
			b.Fatal(err)
		}
		out, err := jsonx.Marshal(converted)
		if err != nil {
			b.Fatal(err)
		}
		// OAuth codex transform round trip done by ForwardAsAnthropic.
		var generic map[string]any
		if err := jsonx.Unmarshal(out, &generic); err != nil {
			b.Fatal(err)
		}
		out, err = jsonx.Marshal(generic)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkProtocolSink += len(out)
	}
}

func BenchmarkProtocolChatToResponsesRequest(b *testing.B) {
	body := benchmarkChatRequestBody(b)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for range b.N {
		var req ChatCompletionsRequest
		if err := jsonx.Unmarshal(body, &req); err != nil {
			b.Fatal(err)
		}
		converted, err := ChatCompletionsToResponses(&req)
		if err != nil {
			b.Fatal(err)
		}
		out, err := jsonx.Marshal(converted)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkProtocolSink += len(out)
	}
}

func BenchmarkProtocolResponsesToAnthropicRequest(b *testing.B) {
	chatBody := benchmarkChatRequestBody(b)
	var chatReq ChatCompletionsRequest
	if err := jsonx.Unmarshal(chatBody, &chatReq); err != nil {
		b.Fatal(err)
	}
	responsesReq, err := ChatCompletionsToResponses(&chatReq)
	if err != nil {
		b.Fatal(err)
	}
	body, err := jsonx.Marshal(responsesReq)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for range b.N {
		var req ResponsesRequest
		if err := jsonx.Unmarshal(body, &req); err != nil {
			b.Fatal(err)
		}
		converted, err := ResponsesToAnthropicRequest(&req)
		if err != nil {
			b.Fatal(err)
		}
		out, err := jsonx.Marshal(converted)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkProtocolSink += len(out)
	}
}

func benchmarkPayloadBytes(payloads [][]byte) int64 {
	var n int64
	for _, p := range payloads {
		n += int64(len(p))
	}
	return n
}

func BenchmarkProtocolResponsesStreamToAnthropic(b *testing.B) {
	payloads := benchmarkResponsesStreamPayloads(b)
	b.SetBytes(benchmarkPayloadBytes(payloads))
	b.ReportAllocs()
	for range b.N {
		state := NewResponsesEventToAnthropicState()
		for _, payload := range payloads {
			var event ResponsesStreamEvent
			if err := jsonx.Unmarshal(payload, &event); err != nil {
				b.Fatal(err)
			}
			for _, evt := range ResponsesEventToAnthropicEvents(&event, state) {
				sse, err := ResponsesAnthropicEventToSSE(evt)
				if err != nil {
					b.Fatal(err)
				}
				benchmarkProtocolSink += len(sse)
			}
		}
	}
}

func BenchmarkProtocolResponsesStreamToChat(b *testing.B) {
	payloads := benchmarkResponsesStreamPayloads(b)
	b.SetBytes(benchmarkPayloadBytes(payloads))
	b.ReportAllocs()
	for range b.N {
		state := NewResponsesEventToChatState()
		for _, payload := range payloads {
			var event ResponsesStreamEvent
			if err := jsonx.Unmarshal(payload, &event); err != nil {
				b.Fatal(err)
			}
			for _, chunk := range ResponsesEventToChatChunks(&event, state) {
				sse, err := ChatChunkToSSE(chunk)
				if err != nil {
					b.Fatal(err)
				}
				benchmarkProtocolSink += len(sse)
			}
		}
	}
}

func BenchmarkProtocolAnthropicStreamToResponses(b *testing.B) {
	payloads := benchmarkAnthropicStreamPayloads(b)
	b.SetBytes(benchmarkPayloadBytes(payloads))
	b.ReportAllocs()
	for range b.N {
		state := NewAnthropicEventToResponsesState()
		for _, payload := range payloads {
			var event AnthropicStreamEvent
			if err := jsonx.Unmarshal(payload, &event); err != nil {
				b.Fatal(err)
			}
			for _, evt := range AnthropicEventToResponsesEvents(&event, state) {
				sse, err := ResponsesEventToSSE(evt)
				if err != nil {
					b.Fatal(err)
				}
				benchmarkProtocolSink += len(sse)
			}
		}
	}
}

func BenchmarkProtocolResponsesResponseToAnthropic(b *testing.B) {
	payloads := benchmarkResponsesStreamPayloads(b)
	var completed ResponsesStreamEvent
	if err := jsonx.Unmarshal(payloads[len(payloads)-1], &completed); err != nil {
		b.Fatal(err)
	}
	body, err := jsonx.Marshal(completed.Response)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for range b.N {
		var resp ResponsesResponse
		if err := jsonx.Unmarshal(body, &resp); err != nil {
			b.Fatal(err)
		}
		out, err := jsonx.Marshal(ResponsesToAnthropic(&resp, "claude-sonnet-4-6"))
		if err != nil {
			b.Fatal(err)
		}
		benchmarkProtocolSink += len(out)
	}
}
