package scheduler

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// TestOpenAICompactSupportTier 验证 tier 分类逻辑。
func TestOpenAICompactSupportTier(t *testing.T) {
	tests := []struct {
		name    string
		account *domain.Account
		want    int
	}{
		{name: "nil", account: nil, want: 0},
		{name: "non openai", account: &domain.Account{Platform: domain.PlatformAnthropic}, want: 0},
		{name: "grok", account: &domain.Account{Platform: domain.PlatformGrok}, want: 2},
		{name: "openai unknown", account: &domain.Account{Platform: domain.PlatformOpenAI, Extra: map[string]any{}}, want: 1},
		{name: "openai supported", account: &domain.Account{Platform: domain.PlatformOpenAI, Extra: map[string]any{"openai_compact_supported": true}}, want: 2},
		{name: "openai unsupported", account: &domain.Account{Platform: domain.PlatformOpenAI, Extra: map[string]any{"openai_compact_supported": false}}, want: 0},
		{name: "force on", account: &domain.Account{Platform: domain.PlatformOpenAI, Extra: map[string]any{"openai_compact_mode": domain.OpenAICompactModeForceOn}}, want: 2},
		{name: "force off overrides probe true", account: &domain.Account{Platform: domain.PlatformOpenAI, Extra: map[string]any{"openai_compact_mode": domain.OpenAICompactModeForceOff, "openai_compact_supported": true}}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OpenAICompactSupportTier(tt.account); got != tt.want {
				t.Fatalf("openAICompactSupportTier(...) = %d, want %d", got, tt.want)
			}
		})
	}
}
