package gateway

import "testing"

func TestHeliumAuditAliasesAreDirectional(t *testing.T) {
	if !isGeminiThinkingTierBaseResponse("gemini-helium-high", "models/gemini-4-helium") ||
		!isGeminiThinkingTierBaseResponse("gemini-4-helium-low", "gemini-helium") ||
		isGeminiThinkingTierBaseResponse("gemini-helium-high", "gemini-4-helium-low") ||
		isGeminiThinkingTierBaseResponse("gemini-helium", "gemini-4-helium-high") {
		t.Fatal("Helium audit must only fold a tier into its base")
	}
}
