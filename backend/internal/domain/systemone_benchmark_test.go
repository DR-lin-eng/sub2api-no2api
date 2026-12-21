package domain

import (
	"fmt"
	"testing"
)

func BenchmarkSystemOneAllowlist(b *testing.B) {
	list := make([]any, 100)
	for i := range list {
		list[i] = fmt.Sprintf("model-%d", i)
	}
	account := Account{Platform: PlatformOllamaCloud, Type: AccountTypeAPIKey, Extra: map[string]any{"allowed_models": list}}
	b.ReportAllocs()
	for b.Loop() {
		if !account.IsModelSupported("model-99") {
			b.Fatal("missing model")
		}
	}
}
