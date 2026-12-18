package protocol

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkGrokResponsesHistory(b *testing.B) {
	for _, n := range []int{100, 1000} {
		for _, tc := range []struct{ name, item string }{
			{"text", `{"type":"message","role":"user","content":"hello"}`},
			{"valid", `{"type":"reasoning","summary":[],"encrypted_content":"opaque"}`},
			{"repair", `{"type":"reasoning","content":null,"encrypted_content":"opaque"}`},
		} {
			b.Run(fmt.Sprintf("%s/%d", tc.name, n), func(b *testing.B) {
				body := []byte(`{"model":"grok-4.7","input":[` + strings.Repeat(tc.item+",", n-1) + tc.item + "]}")
				b.ReportAllocs()
				for b.Loop() {
					if _, err := PatchGrokResponsesBodyBase(body, "grok-4.7"); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
