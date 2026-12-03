package apicompat

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

// The jsonx codec must decode to the same values and encode to the same bytes
// as encoding/json for every protocol type, including wire edge cases.

var jsonxEdgeDocuments = []string{
	`{"candidates":[{"content":{"parts":[{"text":"partial"}]}}]} trailing`,
	`{"type":"response.output_text.delta","delta":"x"}{"type":"second"}`,
	`{"type":"response.output_text.delta","delta":"<a href=\"x\">&amp;</a>\u2028\u2029\ud83d\ude00","sequence_number":0}`,
	`{"type":"response.output_text.delta","delta":"bad \udc00 surrogate","sequence_number":1}`,
	"{\"type\":\"response.output_text.delta\",\"delta\":\"raw \xff\xfe invalid utf8\",\"sequence_number\":2}",
	`{"TYPE":"response.created","Response":{"ID":"resp_case","Status":"completed"},"sequence_number":3}`,
	`{"type":"a","type":"b","sequence_number":4,"sequence_number":5}`,
	`{"type":"response.completed","response":{"id":"r","output":null,"usage":{"input_tokens":1e3,"output_tokens":0,"input_tokens_details":{"cached_tokens":null}}}}`,
	`{"type":"x","unknown":{"deep":[1,2,{"z":null}]},"output_index":-0,"sequence_number":9007199254740993}`,
	`  {"type" : "content_block_delta" , "index":0,"delta":{"type":"input_json_delta","partial_json":"{\"a\": 1}"}}  `,
	`{"model":"m","messages":[{"role":"user","content":  [ {"type":"text","text":"x"} ]  }],"tools":[{"name":"t","input_schema":{ "type" : "object" }}],"metadata":{ "user_id" : "u" }}`,
	`{"model":"m","input":[{"type":"function_call","call_id":"c","name":"n","arguments":{"a":1}},{"type":"function_call_output","call_id":"c","output":[{"type":"input_text","text":"o"}]}]}`,
	`{"model":"m","messages":[{"role":"assistant","content":null,"tool_calls":[{"id":"c","type":"function","function":{"name":"n","arguments":"{}"}}]}],"temperature":0.30000000000000004,"top_p":1e-7}`,
	`{"choices":[{"index":0,"delta":{"content":"hi"},"finish_reason":null}],"usage":{"prompt_tokens":3,"completion_tokens":4,"prompt_tokens_details":{"cached_tokens":2}}}`,
	`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":7,"cache_creation":{"ephemeral_5m_input_tokens":1,"ephemeral_1h_input_tokens":2}}}`,
	`{"type":1}`,
	`{"sequence_number":"7"}`,
	`{"type":"x"`,
	`{"type":"x"} trailing`,
	`null`,
	`[]`,
}

func jsonxEquivalenceTargets() map[string]func() any {
	return map[string]func() any{
		"AnthropicRequest":       func() any { return new(AnthropicRequest) },
		"AnthropicResponse":      func() any { return new(AnthropicResponse) },
		"AnthropicStreamEvent":   func() any { return new(AnthropicStreamEvent) },
		"AnthropicContentBlocks": func() any { return new([]AnthropicContentBlock) },
		"ResponsesRequest":       func() any { return new(ResponsesRequest) },
		"ResponsesInputItems":    func() any { return new([]ResponsesInputItem) },
		"ResponsesResponse":      func() any { return new(ResponsesResponse) },
		"ResponsesStreamEvent":   func() any { return new(ResponsesStreamEvent) },
		"ChatCompletionsRequest": func() any { return new(ChatCompletionsRequest) },
		"ChatCompletionsChunk":   func() any { return new(ChatCompletionsChunk) },
		"ChatCompletionsResp":    func() any { return new(ChatCompletionsResponse) },
		"Map":                    func() any { return new(map[string]any) },
		"Any":                    func() any { return new(any) },
	}
}

func jsonxEquivalenceCorpus(t *testing.T) [][]byte {
	t.Helper()
	corpus := [][]byte{benchmarkAnthropicRequestBody(t), benchmarkChatRequestBody(t)}
	var chatReq ChatCompletionsRequest
	if err := json.Unmarshal(corpus[1], &chatReq); err != nil {
		t.Fatal(err)
	}
	responsesReq, err := ChatCompletionsToResponses(&chatReq)
	if err != nil {
		t.Fatal(err)
	}
	responsesBody, err := json.Marshal(responsesReq)
	if err != nil {
		t.Fatal(err)
	}
	corpus = append(corpus, responsesBody)
	corpus = append(corpus, benchmarkResponsesStreamPayloads(t)...)
	corpus = append(corpus, benchmarkAnthropicStreamPayloads(t)...)
	for _, doc := range jsonxEdgeDocuments {
		corpus = append(corpus, []byte(doc))
	}
	return corpus
}

func requireJSONXMarshalEqual(t *testing.T, label string, v any) {
	t.Helper()
	want, wantErr := json.Marshal(v)
	got, gotErr := jsonx.Marshal(v)
	if (wantErr == nil) != (gotErr == nil) {
		t.Fatalf("%s: marshal error mismatch: std=%v jsonx=%v", label, wantErr, gotErr)
	}
	if string(want) != string(got) {
		t.Fatalf("%s: marshal bytes differ\nstd:   %.400s\njsonx: %.400s", label, want, got)
	}
}

func TestJSONXMatchesEncodingJSONForProtocolTypes(t *testing.T) {
	for i, doc := range jsonxEquivalenceCorpus(t) {
		for name, newTarget := range jsonxEquivalenceTargets() {
			want, got := newTarget(), newTarget()
			wantErr := json.Unmarshal(doc, want)
			gotErr := jsonx.Unmarshal(doc, got)
			if (wantErr == nil) != (gotErr == nil) {
				t.Fatalf("doc %d into %s: unmarshal error mismatch: std=%v jsonx=%v\n%.300s", i, name, wantErr, gotErr, doc)
			}
			if json.Valid(doc) != jsonx.Valid(doc) {
				t.Fatalf("doc %d: Valid mismatch", i)
			}
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("doc %d into %s (err=%v): decoded values differ\nstd:   %#v\njsonx: %#v", i, name, wantErr, want, got)
			}
			if wantErr != nil {
				continue
			}
			requireJSONXMarshalEqual(t, name, want)
		}
	}
}

func TestJSONXMatchesEncodingJSONForConvertedValues(t *testing.T) {
	zero := 0
	values := map[string]any{
		"html and separators": map[string]any{"z": "<script>&\u2028\u2029", "a": []any{nil, true, 1.5}},
		"invalid utf8":        ResponsesStreamEvent{Type: "response.output_text.delta", Delta: "a\xffb\xc0"},
		"control chars":       AnthropicContentBlock{Type: "text", Text: "\x00\x01\x1f\t\n\r\"\\/"},
		"floats":              []float64{0, math.Copysign(0, -1), 1e20, 1e21, 1e-6, 1e-7, 0.1, 123456789.125, math.MaxFloat64, math.SmallestNonzeroFloat64},
		"float32":             []float32{0.1, 1e21, 3.4e38},
		"large ints":          []int64{math.MaxInt64, math.MinInt64},
		"raw message spaces":  AnthropicRequest{Model: "m", System: json.RawMessage(" [ {\"type\" : \"text\"} ] "), Metadata: json.RawMessage("{}")},
		"empty raw message":   ResponsesRequest{Model: "m", Input: json.RawMessage(nil)},
		"nil collections":     ChatCompletionsChunk{Choices: nil},
		"zero indexes":        ResponsesStreamEvent{Type: "response.output_text.done", OutputIndex: 0, ContentIndex: 0, SequenceNumber: 0},
		"anthropic index":     AnthropicStreamEvent{Type: "content_block_start", Index: &zero, ContentBlock: &AnthropicContentBlock{Type: "thinking"}},
		"nan":                 map[string]any{"v": math.NaN()},
		"inf":                 []float64{math.Inf(1)},
		"bytes":               map[string]any{"b": []byte("hi\x00")},
		"invalid raw":         json.RawMessage(`{"a":`),
		"chan":                map[string]any{"c": make(chan int)},
	}
	for label, v := range values {
		requireJSONXMarshalEqual(t, label, v)
	}
}

func FuzzJSONXMatchesEncodingJSON(f *testing.F) {
	for _, doc := range jsonxEdgeDocuments {
		f.Add([]byte(doc))
	}
	for _, payload := range benchmarkAnthropicStreamPayloads(f)[:4] {
		f.Add(payload)
	}
	for _, payload := range benchmarkResponsesStreamPayloads(f)[:4] {
		f.Add(payload)
	}
	targets := jsonxEquivalenceTargets()
	f.Fuzz(func(t *testing.T, doc []byte) {
		if json.Valid(doc) != jsonx.Valid(doc) {
			t.Fatalf("Valid mismatch for %q", doc)
		}
		for name, newTarget := range targets {
			want, got := newTarget(), newTarget()
			wantErr := json.Unmarshal(doc, want)
			gotErr := jsonx.Unmarshal(doc, got)
			if (wantErr == nil) != (gotErr == nil) {
				t.Fatalf("%s: unmarshal error mismatch for %q: std=%v jsonx=%v", name, doc, wantErr, gotErr)
			}
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("%s: decoded values differ for %q (err=%v)\nstd:   %#v\njsonx: %#v", name, doc, wantErr, want, got)
			}
			if wantErr != nil {
				continue
			}
			requireJSONXMarshalEqual(t, name, want)
		}
	})
}

func TestJSONXDeepInvalidToolTreeStaysLinear(t *testing.T) {
	const depth = 64
	doc := `{"type":1}`
	for range depth {
		doc = `{"type":"namespace","tools":[` + doc + `]}`
	}
	doc = `{"model":"m","tools":[` + doc + `]}`
	done := make(chan struct{})
	var want, got ResponsesRequest
	var wantErr, gotErr error
	go func() {
		defer close(done)
		wantErr = json.Unmarshal([]byte(doc), &want)
		gotErr = jsonx.Unmarshal([]byte(doc), &got)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("decoding a deep invalid tool tree did not finish")
	}
	if wantErr == nil || gotErr == nil {
		t.Fatalf("want errors, std=%v jsonx=%v", wantErr, gotErr)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("state differs: std=%#v jsonx=%#v", want, got)
	}
}
