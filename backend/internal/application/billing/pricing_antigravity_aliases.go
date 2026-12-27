package billing

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func NormalizeGeminiThinkingTierAlias(model string) string {
	if i := strings.LastIndexByte(model, '-'); i > 0 {
		switch model[i+1:] {
		case "minimal", "low", "medium", "high", "xhigh", "max", "tiered":
			switch model[:i] {
			case "gemini-3.6-flash", "gemini-3.7-flash", "gemini-3.8-flash", "gemini-4-argon", "gemini-4-carbon", "gemini-4-hydrogen", "gemini-4-neon", "gemini-helium", "gemini-4-helium":
				return model[:i]
			}
		}
	}
	return model
}

// These are exact route identities. An explicit catalog card for the route
// remains authoritative and routing itself never consumes this price alias.
func geminiRoutePriceModel(model string) string {
	switch model {
	case "gemini-4-helium", "gemini-4-helium-eap":
		return "gemini-helium"
	case "gemini-3-pro-high", "gemini-3-pro-low":
		return "gemini-3-pro-preview"
	case domain.AntigravityGemini31ProAgentModel:
		return "gemini-3.1-pro-preview"
	case "gemini-2.5-flash-thinking":
		return "gemini-2.5-flash"
	case "gemini-2.5-flash-image-preview":
		return "gemini-2.5-flash-image"
	default:
		return ""
	}
}

func normalizeAntigravityClaudeTierAlias(model string) string {
	// Avoid building every model/tier combination on each catalog lookup.
	if i := strings.LastIndexByte(model, '-'); i > 0 {
		switch model[i+1:] {
		case "high", "medium", "low":
			switch model[:i] {
			case "claude-opus-5-5", "claude-sonnet-5-5", "claude-opus-5-6", "claude-sonnet-5-6":
				return model[:i]
			}
		}
	}
	return model
}

func isAntigravityThinkingTierAlias(model string) bool {
	return NormalizeGeminiThinkingTierAlias(model) != model || normalizeAntigravityClaudeTierAlias(model) != model
}

func normalizeModelNameForPricing(model string) string {
	// Common Gemini/VertexAI forms:
	// - models/gemini-2.0-flash-exp
	// - publishers/google/models/gemini-2.5-pro
	// - projects/.../locations/.../publishers/google/models/gemini-2.5-pro
	model = strings.TrimSpace(model)
	model = strings.TrimLeft(model, "/")
	model = strings.TrimPrefix(model, "models/")
	model = strings.TrimPrefix(model, "publishers/google/models/")

	if idx := strings.LastIndex(model, "/publishers/google/models/"); idx != -1 {
		model = model[idx+len("/publishers/google/models/"):]
	}
	if idx := strings.LastIndex(model, "/models/"); idx != -1 {
		model = model[idx+len("/models/"):]
	}

	model = strings.TrimLeft(model, "/")
	if canonical := domain.CanonicalizeOpenAIModelAliasSpelling(model); canonical != "" {
		if canonical == "gpt-5.6" {
			return "gpt-5.6-sol"
		}
		if suffix, ok := strings.CutPrefix(canonical, "gpt-5.6-"); ok && (suffix == "max" || domain.IsKnownCodexModelSuffix(suffix)) {
			return "gpt-5.6-sol"
		}
		return canonical
	}
	return normalizeAntigravityClaudeTierAlias(NormalizeGeminiThinkingTierAlias(model))
}
