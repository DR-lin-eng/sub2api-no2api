package gateway

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func TestOpenAISubscriptionLongContextExemptUsesSentModelAndCredentialType(t *testing.T) {
	for _, tc := range []struct {
		name    string
		account *domain.Account
		result  *domain.OpenAIForwardResult
		want    bool
	}{
		{"oauth target", &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}, &domain.OpenAIForwardResult{Model: "custom", UpstreamModel: "gpt-6.1-sol-low"}, true},
		{"setup token target", &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeSetupToken}, &domain.OpenAIForwardResult{Model: "gpt-6.1-sol"}, true},
		{"api key stays priced", &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}, &domain.OpenAIForwardResult{Model: "gpt-6.1-sol"}, false},
		{"billing label does not decide", &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}, &domain.OpenAIForwardResult{Model: "gpt-6-sol", BillingModel: "gpt-6.1-sol"}, false},
		{"invalid suffix", &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}, &domain.OpenAIForwardResult{Model: "gpt-6.1-sol-preview"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := OpenAISubscriptionLongContextExempt(tc.account, tc.result); got != tc.want {
				t.Fatalf("exempt = %t, want %t", got, tc.want)
			}
		})
	}
}

func BenchmarkSubscriptionLongContextExemption(b *testing.B) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	result := &domain.OpenAIForwardResult{UpstreamModel: "gpt-6.1-sol"}
	b.ReportAllocs()
	for b.Loop() {
		if !OpenAISubscriptionLongContextExempt(account, result) {
			b.Fatal("missing exemption")
		}
	}
}
