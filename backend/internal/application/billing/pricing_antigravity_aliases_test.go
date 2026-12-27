package billing

import "testing"

func TestGeminiThinkingRoutePrices(t *testing.T) {
	for _, base := range []string{"gemini-4-argon", "gemini-4-hydrogen", "gemini-4-helium", "gemini-helium"} {
		for _, tier := range []string{"minimal", "low", "medium", "high", "xhigh", "max", "tiered"} {
			if got := NormalizeGeminiThinkingTierAlias(base + "-" + tier); got != base {
				t.Errorf("unexpected price alias %s", got)
			}
		}
	}
}
