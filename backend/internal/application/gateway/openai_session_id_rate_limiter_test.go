package gateway

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func TestOpenAISessionIDRateLimitAppliesOnlyToOpenAIOAuth(t *testing.T) {
	oauth := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	apiKey := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	otherPlatform := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}

	if !openAISessionIDRateLimitApplies(oauth) {
		t.Fatal("OpenAI OAuth account should be rate-limited")
	}
	if openAISessionIDRateLimitApplies(apiKey) {
		t.Fatal("OpenAI API key account must bypass Session ID rate limiting")
	}
	if openAISessionIDRateLimitApplies(otherPlatform) {
		t.Fatal("non-OpenAI account must bypass Session ID rate limiting")
	}
}
