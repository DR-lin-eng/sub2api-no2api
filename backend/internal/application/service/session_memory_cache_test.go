package service

import (
	"fmt"
	"strings"
	"testing"

	appsessions "github.com/DR-lin-eng/sub2api-no2api/internal/application/sessions"
)

func BenchmarkDigestSessionLookupMiss(b *testing.B) {
	for _, n := range []int{100, 1000, 5000} {
		chain := strings.TrimSuffix(strings.Repeat("u:0123456789abc-", n), "-")
		b.Run(fmt.Sprintf("OpenAICompat/messages_%d", n), func(b *testing.B) {
			s := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})
			b.Cleanup(s.CloseOpenAIWSPool)
			account := &Account{ID: 1}
			s.BindOpenAICompatAnthropicDigestPromptCacheKey(account, 1, "u:unrelated", "cache-key", "")
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s.FindOpenAICompatAnthropicDigestPromptCacheKey(account, 1, chain)
			}
		})
		b.Run(fmt.Sprintf("SharedStore/messages_%d", n), func(b *testing.B) {
			s := appsessions.NewDigestSessionStore()
			b.Cleanup(s.Close)
			s.Save(1, "prefix", "u:unrelated", "uuid", 1, "")
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s.Find(1, "prefix", chain)
			}
		})
	}
}
