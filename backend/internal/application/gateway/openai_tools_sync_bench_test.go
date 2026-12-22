package gateway

import (
	"bytes"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func BenchmarkOpenAIWSInputHintsLarge(b *testing.B) {
	for _, tt := range []struct{ name, tools string }{
		{"ordinary", ""},
		{"function", `,"tools":[{"type":"function","name":"keep","parameters":{"type":"object"}}]`},
		{"placeholder", `,"tools":[{"type":"none"},{"type":"function","name":"keep","parameters":{"type":"object"}}]`},
	} {
		b.Run(tt.name, func(b *testing.B) {
			body := append([]byte(`{"type":"response.create","model":"gpt-6.3-astra","input":"`), bytes.Repeat([]byte("x"), 1<<20)...)
			body = append(body, `"`+tt.tools+`}`...)
			account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, _, err := normalizeOpenAIWSInputHints(body, account); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
