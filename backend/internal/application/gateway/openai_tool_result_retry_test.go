package gateway

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestToolResultRetryClassifiesOnlyTransientErrors(t *testing.T) {
	const msg = openAIReplayUnsafeTransientFailureMessage
	for _, payload := range []string{
		`{"type":"response.failed","response":{"error":{"code":"server_error","message":"` + msg + `"}}}`,
		`{"type":"error","code":"upstream_unavailable","message":"` + msg + `"}`,
		`{"error":{"message":"` + msg + `"}}`,
		`{"type":"error","error":{"code":"slow_down"}}`,
	} {
		require.True(t, openAIToolResultTransientFailure([]byte(payload)), payload)
	}
	for _, payload := range []string{
		`{"type":"response.output_text.delta","delta":"` + msg + `"}`,
		`{"type":"error","code":"invalid_request_error","message":"` + msg + `"}`,
		`{"type":"error","error":{"code":"content_policy_violation","message":"` + msg + `"}}`,
		`{"type":"error","error":{"code":"server_error","message":"a different error"}}`,
		`{"type":"response.failed","response":{"error":{"message":"` + msg + `"},"usage":{"input_tokens":1}}}`,
		`{"type":"response.failed","response":{"error":{"message":"` + msg + `"},"output":[{"type":"function_call"}]}}`,
		`{"type":"error","error":{"message":"` + msg + `","status":403}}`,
	} {
		require.False(t, openAIToolResultTransientFailure([]byte(payload)), payload)
	}
}

func TestToolResultRetryRequiresCompleteHistory(t *testing.T) {
	const call = `{"id":"fc_1","type":"function_call","name":"read","call_id":"a","arguments":"{}"}`
	const output = `{"type":"function_call_output","call_id":"a","output":"result"}`
	const secondCall = `{"type":"custom_tool_call","name":"find","call_id":"b","input":"x"}`
	const secondOutput = `{"type":"custom_tool_call_output","call_id":"b","output":"ok"}`
	t.Run("missing parallel result on a new connection", func(t *testing.T) {
		var h openAIWSToolHistory
		defer h.stop()
		h.begin([]byte(`{"input":"first"}`), "gpt-5")
		h.observe("response.completed", []byte(`{"response":{"id":"resp_1","output":[`+call+","+secondCall+`]}}`))
		h.begin([]byte(`{"previous_response_id":"resp_1","input":[`+output+`]}`), "gpt-5")
		require.Empty(t, h.retryPayload())
	})
	require.True(t, openAICompleteToolResultRequest([]byte(`{"input":[`+call+","+secondCall+","+secondOutput+","+output+`]}`)))
	for _, input := range []string{
		output, output + "," + call, call + "," + secondOutput, call + "," + output + "," + output,
		call + "," + secondCall + "," + output, call + "," + output + `,{"role":"user","content":"new question"}`,
		call + `,{"type":"function_call_output","call_id":"a"}`,
		`{"type":"item_reference","id":"a"},` + output,
	} {
		require.False(t, openAICompleteToolResultRequest([]byte(`{"input":[`+input+`]}`)), input)
	}
	for _, test := range []struct {
		name, fields string
		allowed      bool
	}{
		{"valid", `"previous_response_id":"resp_1"`, true},
		{"different parent", `"previous_response_id":"resp_else"`, false},
		{"changed window", `"previous_response_id":"resp_1","client_metadata":{"x-codex-window-id":"new"}`, false},
		{"hosted tool", `"previous_response_id":"resp_1","tools":[{"type":"web_search"}]`, false},
		{"stored", `"previous_response_id":"resp_1","store":true`, false},
		{"background", `"previous_response_id":"resp_1","background":true`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var h openAIWSToolHistory
			defer h.stop()
			h.begin([]byte(`{"input":"first","client_metadata":{"x-codex-window-id":"old"}}`), "gpt-5")
			h.observe("response.completed", []byte(`{"type":"response.completed","response":{"id":"resp_1","output":[`+call+`]}}`))
			h.begin([]byte(`{"type":"response.create",`+test.fields+`,"input":[`+output+`]}`), "gpt-5")
			payload := h.retryPayload()
			if !test.allowed {
				require.Empty(t, payload)
				return
			}
			require.False(t, gjson.GetBytes(payload, "previous_response_id").Exists())
			require.Equal(t, "first", gjson.GetBytes(payload, "input.0.content").Str)
			require.Equal(t, "result", gjson.GetBytes(payload, "input.2.output").Str)
			h.observe("response.failed", []byte(`{"type":"response.failed","response":{"id":"resp_2"}}`))
			h.begin([]byte(`{"previous_response_id":"resp_2","input":[`+output+`]}`), "gpt-5")
			require.Empty(t, h.retryPayload())
		})
	}
}

func TestToolResultHistoryReleasesReservations(t *testing.T) {
	var h openAIWSToolHistory
	defer h.stop()
	h.begin([]byte(`{"input":"first"}`), "gpt-5")
	require.Positive(t, h.budget.bytes)
	h.observe("response.completed", []byte(`{"response":{"id":"resp_1","output":[]}}`))
	require.True(t, h.budget.reserve(openAIWSBridgeHistoryLimit-h.budget.bytes))
	h.begin([]byte(`{"previous_response_id":"resp_1","input":[{"type":"function_call_output","call_id":"a","output":"ok"}]}`), "gpt-5")
	require.Empty(t, h.retryPayload())
	require.Zero(t, h.budget.bytes)
	require.Empty(t, h.input)
	h.begin([]byte(`{"input":"new root"}`), "gpt-5")
	require.Positive(t, h.budget.bytes)
	h.stop()
	h.begin([]byte(`{"input":"late frame"}`), "gpt-5")
	require.Zero(t, h.budget.bytes)
	require.Empty(t, h.input)
}
