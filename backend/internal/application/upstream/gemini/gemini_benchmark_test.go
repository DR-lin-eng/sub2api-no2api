package gemini

import (
	"strings"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

func BenchmarkGeminiAccounting(b *testing.B) {
	body := []byte(`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"` + strings.Repeat("A", 1<<20) + `"}}]}}],"usageMetadata":{"promptTokenCount":42,"candidatesTokenCount":18,"thoughtsTokenCount":4,"candidatesTokensDetails":[{"modality":"IMAGE","tokenCount":15}]}}`)
	small := []byte(`{"usageMetadata":{"promptTokenCount":42,"candidatesTokenCount":18,"thoughtsTokenCount":4,"candidatesTokensDetails":[{"modality":"IMAGE","tokenCount":15}]}}`)
	req := []byte(`{"generationConfig":{"imageConfig":{"imageSize":"4K"}},"contents":[{"parts":[{"text":"` + strings.Repeat("A", 1<<20) + `"}]}]}`)
	for name, data := range map[string][]byte{"UsageSmall": small, "UsageLarge": body} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				u := gatewayprotocol.ExtractGeminiUsage(data)
				if u == nil || u.OutputTokens != 22 || u.ImageOutputTokens != 15 {
					b.Fatal(u)
				}
			}
		})
	}
	b.Run("ImageCount", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if countGeminiImageOutputs(body) != 1 {
				b.Fatal("count")
			}
		}
	})
	b.Run("ImageSize", func(b *testing.B) {
		svc := &GeminiMessagesCompatService{}
		b.ReportAllocs()
		for b.Loop() {
			if svc.extractImageInputSize(req) != "4K" {
				b.Fatal("size")
			}
		}
	})
}
