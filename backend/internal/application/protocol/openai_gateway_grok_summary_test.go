package protocol

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSanitizeGrokResponsesModelInputEnsuresReasoningSummary(t *testing.T) {
	body := []byte(`{"input":[
		{"type":"message","role":"user","content":"hi"},
		{"type":"reasoning","encrypted_content":"enc-missing-summary"},
		{"type":"reasoning","encrypted_content":"enc-null-summary","summary":null},
		{"type":"reasoning","encrypted_content":"enc-malformed-summary","summary":"invalid"},
		{"type":"reasoning","encrypted_content":"enc-keep-summary","summary":[{"type":"summary_text","text":"keep"}]},
		{"type":"message","role":"user","content":"again"}
	]}`)

	patched, err := PatchGrokResponsesBody(body, "grok-4.7")
	require.NoError(t, err)

	require.Equal(t, "enc-missing-summary", gjson.GetBytes(patched, "input.1.encrypted_content").String())
	require.JSONEq(t, `[]`, gjson.GetBytes(patched, "input.1.summary").Raw)

	require.Equal(t, "enc-null-summary", gjson.GetBytes(patched, "input.2.encrypted_content").String())
	require.JSONEq(t, `[]`, gjson.GetBytes(patched, "input.2.summary").Raw)

	require.Equal(t, "enc-malformed-summary", gjson.GetBytes(patched, "input.3.encrypted_content").String())
	require.JSONEq(t, `[]`, gjson.GetBytes(patched, "input.3.summary").Raw)

	require.Equal(t, "enc-keep-summary", gjson.GetBytes(patched, "input.4.encrypted_content").String())
	require.JSONEq(t, `[{"type":"summary_text","text":"keep"}]`, gjson.GetBytes(patched, "input.4.summary").Raw)
}

func TestGrokReasoningInputSingleAndEscaped(t *testing.T) {
	body := []byte(`  {"input":{"type":"reas\u006fning","s\u0075mmary":null,"content":null,"number":9007199254740993},"outside":{"type":"reasoning"}}`)
	got := normalizeGrokReasoningInput(body)
	require.JSONEq(t, `{"input":{"type":"reasoning","summary":[],"number":9007199254740993},"outside":{"type":"reasoning"}}`, string(got))
	require.Contains(t, string(got), "9007199254740993")
	require.Equal(t, got, normalizeGrokReasoningInput(got))
}

func TestGrokInputNullFields(t *testing.T) {
	body := []byte(`{"outside":null,"input":[{"role":"user","content":null,"id":9007199254740993,"extra":[null,{"x":null}]},{"type":"compaction","opaque":null}]}`)
	out := stripGrokInputNullFields(body)
	require.JSONEq(t, `{"outside":null,"input":[{"role":"user","id":9007199254740993,"extra":[null,{}]},{"type":"compaction","opaque":null}]}`, string(out))
	require.Contains(t, string(out), "9007199254740993")
	require.Equal(t, out, stripGrokInputNullFields(out))
	single, err := PatchGrokResponsesBodyBase([]byte(`{"input":{"role":"user","content":null}}`), "grok-4.7")
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(single, "input.content").Exists())
}
