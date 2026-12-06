package openaiws

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenAIWSSizeReplaySafety(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want bool
	}{
		{"text", `{"input":"full conversation","store":false}`, true},
		{"full tool history", `{"input":[{"type":"function_call","call_id":"call_1","name":"read","arguments":"{}"},{"type":"function_call_output","call_id":"call_1","output":"large result"}],"tools":[{"type":"function","name":"read"}]}`, true},
		{"local namespace tools", `{"input":"hello","tools":[{"type":"namespace","name":"local","tools":[{"type":"function","name":"read"}]}]}`, true},
		{"incremental response", `{"previous_response_id":"resp_server_state","input":"next"}`, false},
		{"missing tool call", `{"input":[{"type":"function_call_output","call_id":"missing","output":"not full history"}]}`, false},
		{"unresolved reference", `{"input":[{"type":"item_reference","id":"server_only"}]}`, false},
		{"store side effect", `{"input":"hello","store":true}`, false},
		{"background side effect", `{"input":"hello","background":true}`, false},
		{"conversation state", `{"input":"hello","conversation":"conv_server_only"}`, false},
		{"hosted tool", `{"input":"hello","tools":[{"type":"mcp"}]}`, false},
		{"hosted image generation", `{"input":"hello","tools":[{"type":"image_generation"}]}`, false},
		{"nested hosted tool", `{"input":"hello","tools":[{"type":"namespace","tools":[{"type":"mcp"}]}]}`, false},
		{"Lite hosted tool", `{"input":[{"type":"additional_tools","tools":[{"type":"web_search"}]}]}`, false},
		{"ambiguous storage", `{"input":"hello","store":false,"store":true}`, false},
		{"ambiguous tool type", `{"input":"hello","tools":[{"type":"function","type":"mcp"}]}`, false},
		{"ambiguous input", `{"input":"hello","input":[{"type":"function_call_output","call_id":"missing"}]}`, false},
		{"invalid JSON", `{"input":`, false},
	} {
		t.Run(tc.name, func(t *testing.T) { require.Equal(t, tc.want, OpenAIWSHTTPReplaySafeBody([]byte(tc.body))) })
	}
}
