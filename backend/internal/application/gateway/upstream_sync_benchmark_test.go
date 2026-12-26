package gateway

import (
	"strings"
	"testing"
)

func BenchmarkUpstreamSync(b *testing.B) {
	for _, tc := range []struct {
		name    string
		updates bool
	}{{"ordinary", false}, {"configuration", true}} {
		input := strings.Repeat(`{"role":"user","content":"the same short input"},`, 1000)
		if tc.updates {
			input += `{"type":"configuration_update","reasoning":{"effort":"high"}},`
		}
		body := []byte(`{"model":"gpt-6.3-astra","input":[` + input + `{"role":"user","content":"last"}],"reasoning":{"effort":"low"}}`)
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = extractOpenAIReasoningEffortFromBody(body, "gpt-6.3-astra")
			}
		})
	}
	body := []byte(`{"messages":[` + strings.Repeat(`{"role":"user","content":"question"},{"role":"assistant","content":"answer"},`, 500) + `{"role":"user","content":"last"},{"role":"system","content":"CRITICAL: Respond with TEXT ONLY. Do NOT call any tools.\n\nMore"}]}`)
	b.Run("compact", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = isClaudeCodeCompactionRequest(body)
		}
	})
}

func BenchmarkPersistentUsageHistory(b *testing.B) {
	for _, kind := range []string{"ordinary", "update"} {
		input := strings.Repeat(`{"role":"user","content":"`+strings.Repeat("a", 1000)+`"},`, 1024)
		if kind == "update" {
			input += `{"type":"configuration_update","reasoning":{"effort":"disabled"}},`
		}
		body := []byte(`{"model":"gpt-6.3-astra","input":[` + input + `{"role":"user","content":"last"}],"reasoning":{"effort":"low"}}`)
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = extractOpenAIReasoningEffortFromBody(body, "gpt-6.3-astra")
			}
		})
	}
}
