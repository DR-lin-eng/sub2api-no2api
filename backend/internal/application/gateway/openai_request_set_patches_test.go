package gateway

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func TestOpenAIRequestSetPatchesMatchSequentialSemantics(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		patches      []OpenAIRequestPatch
		batched      bool
	}{
		{"insert roots", `"model":"gpt-5"`, []OpenAIRequestPatch{{path: "instructions", value: "help"}, {path: "reasoning.effort", value: "none"}}, true},
		{"replace roots in reverse order", `"model":"gpt-5","reasoning":{"effort":"high","extension":9007199254740993}`, []OpenAIRequestPatch{{path: "reasoning.effort", value: "low"}, {path: "model", value: "gpt-5.1"}}, true},
		{"same root and parent replacement", `"reasoning":null`, []OpenAIRequestPatch{{path: "reasoning.effort", value: "low"}, {path: "reasoning", value: map[string]any{"summary": "auto"}}, {path: "reasoning.effort", value: "high"}}, true},
		{"escaped source key", `"m\u006fdel":"gpt-5"`, []OpenAIRequestPatch{{path: "model", value: "gpt-5.1"}, {path: "store", value: false}}, true},
		{"unicode and raw numbers", `"model":"gpt-5"`, []OpenAIRequestPatch{{path: "instructions", value: "你好🙂\n<>&\u2028"}, {path: "metadata", value: json.RawMessage(`{"nonce":9007199254740993}`)}}, true},
		{"no changes", `"model":"gpt-5","stream":true`, []OpenAIRequestPatch{{path: "model", value: "gpt-5"}, {path: "stream", value: true}}, true},
		{"duplicate source root fallback", `"model":"first","model":"second"`, []OpenAIRequestPatch{{path: "model", value: "third"}, {path: "stream", value: true}}, false},
		{"delete fallback", `"model":"gpt-5","previous_response_id":"resp_1"`, []OpenAIRequestPatch{{path: "model", value: "gpt-5.1"}, {path: "previous_response_id", delete: true}}, false},
		{"array path fallback", `"tools":[{"name":"old"}]`, []OpenAIRequestPatch{{path: "tools.0.name", value: "new"}, {path: "stream", value: false}}, false},
		{"large subtree fallback", `"model":"gpt-5"`, []OpenAIRequestPatch{{path: "input", value: []any{}}, {path: "stream", value: true}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(" {" + tc.fields + `,"input":[{"nonce":9007199254740993,"content":"` + strings.Repeat("payload ", 10000) + `"}]} ` + "\n")
			original := bytes.Clone(body)
			want, err := serialOpenAIRequestPatches(body, tc.patches)
			require.NoError(t, err)
			_, batched, err := applyOpenAIRequestSetPatches(body, tc.patches)
			require.NoError(t, err)
			require.Equal(t, tc.batched, batched)
			view := NewOpenAIRequestView(body)
			view.patches = tc.patches
			got, err := view.ApplyPatches()
			require.NoError(t, err)
			require.True(t, json.Valid(got))
			require.JSONEq(t, string(want), string(got))
			require.Equal(t, original, body, "patches must not mutate a body shared with failover attempts")
			if tc.name != "large subtree fallback" {
				require.Equal(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(got, "input").Raw, "untouched input must stay byte-exact")
			}
		})
	}
}

func TestOpenAIRequestSetPatchesEmptyObjectAndEncodingError(t *testing.T) {
	body := []byte("{" + strings.Repeat(" ", OpenAIRequestPatchBatchMinBytes) + "}\n")
	patches := []OpenAIRequestPatch{{path: "model", value: "gpt-5"}, {path: "reasoning.effort", value: "none"}}
	got, applied, err := applyOpenAIRequestSetPatches(body, patches)
	require.NoError(t, err)
	require.True(t, applied)
	require.JSONEq(t, `{"model":"gpt-5","reasoning":{"effort":"none"}}`, string(got))
	patches[1].value = make(chan int)
	got, applied, err = applyOpenAIRequestSetPatches(body, patches)
	require.Error(t, err)
	require.True(t, applied)
	require.Nil(t, got)
	require.NotContains(t, string(body), "model")
}

func serialOpenAIRequestPatches(body []byte, patches []OpenAIRequestPatch) ([]byte, error) {
	for _, patch := range patches {
		var err error
		if patch.delete {
			body, err = sjson.DeleteBytes(body, patch.path)
		} else {
			body, err = sjson.SetBytes(body, patch.path, patch.value)
		}
		if err != nil {
			return nil, err
		}
	}
	return body, nil
}

func FuzzOpenAIRequestSetPatches(f *testing.F) {
	for _, body := range []string{`{}`, `{"model":"gpt-5","reasoning":{"effort":"high"}}`, `{"model":"first","model":"second"}`, `{"reasoning":null}`, `{"reasoning":"text"}`, `{"reasoning":{"effort":"a","effort":"b"}}`} {
		f.Add(body, "reasoning.effort", "model")
	}
	f.Fuzz(func(t *testing.T, raw, first, second string) {
		if len(raw) > 4096 || len(first) > 80 || len(second) > 80 || !json.Valid([]byte(raw)) ||
			!IsOpenAIRequestLiteralPatchPath(first) || !IsOpenAIRequestLiteralPatchPath(second) {
			return
		}
		trimmed := bytes.TrimSpace([]byte(raw))
		if len(trimmed) < 2 || trimmed[0] != '{' {
			return
		}
		body := bytes.Clone(trimmed[:len(trimmed)-1])
		if len(bytes.TrimSpace(body[1:])) > 0 {
			body = append(body, ',')
		}
		body = append(body, `"_padding":"`...)
		body = append(body, bytes.Repeat([]byte{'x'}, OpenAIRequestPatchBatchMinBytes)...)
		body = append(body, '"', '}')
		patches := []OpenAIRequestPatch{{path: first, value: "你好<>&\n"}, {path: second, value: int64(9007199254740993)}}
		want, wantErr := serialOpenAIRequestPatches(body, patches)
		view := NewOpenAIRequestView(body)
		view.patches = patches
		got, err := view.ApplyPatches()
		if wantErr != nil {
			require.Error(t, err)
			return
		}
		require.NoError(t, err)
		require.JSONEq(t, string(want), string(got))
	})
}
