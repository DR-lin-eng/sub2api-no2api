package gateway

import (
	"encoding/json"
	"strings"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

var benchmarkOpenAIContentSessionSeed string

func BenchmarkDeriveOpenAIContentSessionSeedLargeBody(b *testing.B) {
	largeHistory := strings.Repeat("payload", 1<<17)
	tests := []struct {
		name string
		body []byte
	}{
		{name: "ChatCompletions", body: []byte(`{"model":"gpt-5.4","tools":[{"type":"function","function":{"name":"lookup"}}],"messages":[{"role":"system","content":"Be concise."},{"role":"user","content":"Hello"},{"role":"assistant","content":"` + largeHistory + `"},{"role":"user","content":"Follow-up"}]}`)},
		{name: "Responses", body: []byte(`{"model":"gpt-5.4","instructions":"Be concise.","tools":[{"type":"function","name":"lookup"}],"input":[{"role":"system","content":"System prompt"},{"role":"user","content":"Hello"},{"role":"assistant","content":"` + largeHistory + `"}]}`)},
	}

	for _, test := range tests {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(test.body)))
			for range b.N {
				benchmarkOpenAIContentSessionSeed = gatewayprotocol.DeriveOpenAIContentSessionSeed(test.body)
			}
		})
	}
}

// BenchmarkNormalizeCompatSeedJSONLargeContent compares the streaming
// canonicalizer with the encoding/json reference for upstream #9241 inputs:
// large tool schemas and inline base64 images in seed-bearing content.
func BenchmarkNormalizeCompatSeedJSONLargeContent(b *testing.B) {
	var tools strings.Builder
	_ = tools.WriteByte('[')
	for i := range 64 {
		if i > 0 {
			_ = tools.WriteByte(',')
		}
		_, _ = tools.WriteString(`{"type":"function","name":"tool_` + strings.Repeat("x", i%7+1) + `","description":"` + strings.Repeat("describe the tool behaviour ", 40) + `","parameters":{"type":"object","properties":{"path":{"type":"string"},"limit":{"type":"integer"}},"required":["path"]}}`)
	}
	_ = tools.WriteByte(']')
	image := `[{"type":"input_text","text":"describe"},{"type":"input_image","image_url":"data:image/png;base64,` + strings.Repeat("QUJDRA==", 1<<16) + `"}]`
	inputs := []struct {
		name string
		raw  json.RawMessage
	}{
		{name: "Tools", raw: json.RawMessage(tools.String())},
		{name: "InlineImage", raw: json.RawMessage(image)},
	}
	for _, input := range inputs {
		for _, impl := range []struct {
			name string
			fn   func(json.RawMessage) string
		}{
			{name: "Streaming", fn: gatewayprotocol.NormalizeCompatSeedJSON},
			{name: "Decoded", fn: gatewayprotocol.NormalizeCompatSeedJSONDecoded},
		} {
			b.Run(input.name+"/"+impl.name, func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(input.raw)))
				for range b.N {
					benchmarkOpenAIContentSessionSeed = impl.fn(input.raw)
				}
			})
		}
	}
}
