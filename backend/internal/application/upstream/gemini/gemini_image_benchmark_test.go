package gemini

import (
	"strings"
	"testing"
)

func BenchmarkGeminiCandidateImages(b *testing.B) {
	for _, tc := range []struct{ name, parts string }{
		{"text", `{"text":"hello"}`},
		{"mirrors", strings.Repeat(`{"inlineData":{"mimeType":"image/png","data":"aa"}},{"fileData":{"mimeType":"image/png","fileUri":"url"}},`, 15) + `{"text":"x"}`},
		{"large", `{"inlineData":{"mimeType":"image/png","data":"` + strings.Repeat("A", 1<<20) + `"}}`},
	} {
		payload := []byte(`{"candidates":[{"content":{"parts":[` + tc.parts + `]}}]}`)
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				countGeminiImageOutputs(payload)
			}
		})
	}
}
