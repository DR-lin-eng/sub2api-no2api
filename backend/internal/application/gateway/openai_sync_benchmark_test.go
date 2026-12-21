package gateway

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

func BenchmarkResponsesSync(b *testing.B) {
	for _, tc := range []struct{ name, metadata string }{{"NoHints", ""}, {"Metadata", `,"internal_chat_message_metadata_passthrough":{"a":true}`}} {
		item := `{"role":"user","content":"` + strings.Repeat("x", 4096) + `"` + tc.metadata + `}`
		body := []byte(`{"model":"gpt-5.5","store":false,"stream":true,"input":[` + strings.Repeat(item+",", 127) + item + "]}")
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				result, changed, err := normalizeOpenAIPassthroughOAuthBody(body, false)
				if err != nil || changed != (tc.metadata != "") || len(result) == 0 {
					b.Fatal("metadata")
				}
			}
		})
	}
	const event = "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"x\"}\n\n"
	stream := []byte(strings.Repeat(event, 128))
	b.Run("SSE", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			scanner := newOpenAISSEJSONDocumentScanner(bufio.NewScanner(bytes.NewReader(stream)))
			n := 0
			for scanner.Scan() {
				n++
			}
			if scanner.Err() != nil || n != 384 {
				b.Fatal(n)
			}
		}
	})
}
