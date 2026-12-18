package openaivideo

import (
	"strings"
	"testing"
)

func BenchmarkVideoReferenceRewrite(b *testing.B) {
	body := []byte(strings.Replace(requestBody, "What changed?", strings.Repeat("a", 48<<10), 1))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := RewriteReferenceFileID(body, "file-control", "file-relay"); err != nil {
			b.Fatal(err)
		}
	}
}
