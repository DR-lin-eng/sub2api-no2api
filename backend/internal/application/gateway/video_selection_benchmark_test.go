package gateway

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func BenchmarkVideoReadSelection(b *testing.B) {
	svc := new(OpenAIGatewayService)
	account := &domain.Account{ID: 15, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "fixture", "plan_type": "plus"}, Extra: map[string]any{domain.CodexVideoReadBridgeExtraKey: true}}
	b.ReportAllocs()
	for b.Loop() {
		if svc.OpenAIVideoCandidateVeto(b.Context(), nil, account, "gpt-5.4") != "" {
			b.Fatal("unexpected veto")
		}
	}
}
