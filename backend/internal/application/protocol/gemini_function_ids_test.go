package protocol

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGeminiFunctionIDsPreservePayloadAndPairParallelCalls(t *testing.T) {
	body := []byte(`{ "large":9007199254740993, "contents":[
		{"role":"model","parts":[{"functionCall":{"name":"tool","args":{"n":9007199254740993}}},{"functionCall":{"name":"tool","id":"existing","args":{}}},{"functionCall":{"name":"tool","id":null,"args":{}}}]},
		{"role":"user","parts":[{"functionResponse":{"name":"tool","id":"existing","response":{}}},{"functionResponse":{"name":"tool","response":{"n":9007199254740993}}},{"functionResponse":{"name":"tool","response":{}}}]}
	], "media": "unchanged bytes" }`)
	out := EnsureGeminiFunctionCallIDs(body)
	require.True(t, gjson.ValidBytes(out), string(out))
	require.Equal(t, "call_0_0", gjson.GetBytes(out, "contents.0.parts.0.functionCall.id").Str)
	require.Equal(t, "existing", gjson.GetBytes(out, "contents.1.parts.0.functionResponse.id").Str)
	require.Equal(t, "call_0_0", gjson.GetBytes(out, "contents.1.parts.1.functionResponse.id").Str)
	require.Equal(t, "call_0_2", gjson.GetBytes(out, "contents.1.parts.2.functionResponse.id").Str)
	require.Contains(t, string(out), `"large":9007199254740993`)
	require.Contains(t, string(out), `"args":{"n":9007199254740993}`)
	require.Contains(t, string(out), `"media": "unchanged bytes" }`)
	require.Equal(t, out, EnsureGeminiFunctionCallIDs(out), "replay IDs must be stable")
}

func TestGeminiFunctionIDsDoNotCollideOrCrossModelTurns(t *testing.T) {
	body := []byte(`{"contents":[{"role":"model","parts":[{"functionCall":{"name":"tool"}},{"functionCall":{"name":"tool","id":"call_0_0"}}]},{"role":"model","parts":[{"text":"new turn"}]},{"role":"user","parts":[{"functionResponse":{"name":"tool","response":{}}}]}]}`)
	out := EnsureGeminiFunctionCallIDs(body)
	require.Equal(t, "call_0_0_1", gjson.GetBytes(out, "contents.0.parts.0.functionCall.id").Str)
	require.False(t, gjson.GetBytes(out, "contents.2.parts.0.functionResponse.id").Exists())
}

func TestGeminiFunctionIDsAcceptEscapedKeysAndPreserveCompleteHistory(t *testing.T) {
	for _, body := range []string{
		`{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`,
		`{"contents":[{"role":"model","parts":[{"functionCall":{"name":"f","id":"kept"}}]},{"role":"user","parts":[{"functionResponse":{"name":"f","id":"kept","response":{}}}]}]}`,
	} {
		require.Equal(t, body, string(EnsureGeminiFunctionCallIDs([]byte(body))))
	}
	out := EnsureGeminiFunctionCallIDs([]byte(`{"contents":[{"role":"model","parts":[{"function\u0043all":{"name":"f"}}]}]}`))
	require.Equal(t, "call_0_0", gjson.GetBytes(out, "contents.0.parts.0.functionCall.id").Str)
}

func BenchmarkGeminiFunctionIDs(b *testing.B) {
	for name, parts := range map[string]string{
		"ordinary": `{"text":"hello"}`,
		"repair":   `{"functionCall":{"name":"tool","args":{"n":9007199254740993}}}`,
		"complete": `{"functionCall":{"name":"tool","id":"kept","args":{}}}`,
	} {
		body := []byte(`{"contents":[{"role":"user","parts":[{"inlineData":{"data":"` + strings.Repeat("a", 1<<20) + `"}}]},{"role":"model","parts":[` + parts + `]}]}`)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				_ = EnsureGeminiFunctionCallIDs(body)
			}
		})
	}
}

func TestGeminiFunctionIDsReuseExplicitResponseForLostCallID(t *testing.T) {
	for _, id := range []string{"sdk-original", "call_0_0"} {
		body := []byte(`{"contents":[{"role":"model","parts":[{"functionCall":{"name":"tool","args":{}}}]},{"role":"user","parts":[{"functionResponse":{"name":"tool","id":"` + id + `","response":{}}}]}]}`)
		out := EnsureGeminiFunctionCallIDs(body)
		require.Equal(t, id, gjson.GetBytes(out, "contents.0.parts.0.functionCall.id").Str)
		require.Equal(t, id, gjson.GetBytes(out, "contents.1.parts.0.functionResponse.id").Str)
	}
}
