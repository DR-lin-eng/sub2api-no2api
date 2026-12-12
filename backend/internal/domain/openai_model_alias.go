package domain

import (
	"strings"
)

func LastOpenAIModelSegment(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	if strings.Contains(model, "/") {
		parts := strings.Split(model, "/")
		model = parts[len(parts)-1]
	}
	return strings.TrimSpace(model)
}

func CanonicalizeOpenAIModelAliasSpelling(model string) string {
	model = strings.ToLower(LastOpenAIModelSegment(model))
	if model == "" {
		return ""
	}

	normalized := strings.ReplaceAll(model, "_", "-")
	normalized = strings.Join(strings.Fields(normalized), "-")
	for strings.Contains(normalized, "--") {
		normalized = strings.ReplaceAll(normalized, "--", "-")
	}

	if strings.HasPrefix(normalized, "gpt5") {
		normalized = "gpt-5" + strings.TrimPrefix(normalized, "gpt5")
	}
	if strings.HasPrefix(normalized, "gpt6") {
		normalized = "gpt-6" + strings.TrimPrefix(normalized, "gpt6")
	}
	if !strings.HasPrefix(normalized, "gpt-") && !strings.Contains(normalized, "codex") {
		return ""
	}

	replacements := []struct {
		from string
		to   string
	}{
		{"gpt-6sol", "gpt-6-sol"},
		{"gpt-6luna", "gpt-6-luna"},
		{"gpt-5.4mini", "gpt-5.4-mini"},
		{"gpt-5.4nano", "gpt-5.4-nano"},
		{"gpt-5.3-codexspark", "gpt-5.3-codex-spark"},
		{"gpt-5.3codexspark", "gpt-5.3-codex-spark"},
		{"gpt-5.3codex", "gpt-5.3-codex"},
	}
	for _, replacement := range replacements {
		normalized = strings.ReplaceAll(normalized, replacement.from, replacement.to)
	}
	return normalized
}

func NormalizeKnownOpenAICodexModel(model string) string {
	normalized := CanonicalizeOpenAIModelAliasSpelling(model)
	if normalized == "" {
		return ""
	}

	if mapped := getNormalizedCodexModel(normalized); mapped != "" {
		return mapped
	}
	if strings.HasSuffix(normalized, "-openai-compact") {
		if mapped := getNormalizedCodexModel(strings.TrimSuffix(normalized, "-openai-compact")); mapped != "" {
			return mapped
		}
	}

	switch {
	case IsOpenAIGPT6FamilyVariant(normalized, "gpt-6.3-astra-healthcare"):
		return "gpt-6.3-astra-healthcare"
	case IsOpenAIGPT6FamilyVariant(normalized, "gpt-6.3-astra"):
		return "gpt-6.3-astra"
	case IsOpenAIGPT6FamilyVariant(normalized, "gpt-6.2-astra"):
		return "gpt-6.2-astra"
	case IsOpenAIGPT6FamilyVariant(normalized, "gpt-6.2-sol"):
		return "gpt-6.2-sol"
	case normalized == "gpt-6-astra-max" || isKnownOpenAIModelVariant(normalized, "gpt-6-astra"):
		return "gpt-6-astra"
	case normalized == "gpt-6.1-sol-max" || isKnownOpenAIModelVariant(normalized, "gpt-6.1-sol"):
		return "gpt-6.1-sol"
	case normalized == "gpt-6.1-terra-max" || isKnownOpenAIModelVariant(normalized, "gpt-6.1-terra"):
		return "gpt-6.1-terra"
	case normalized == "gpt-6-sol-max" || isKnownOpenAIModelVariant(normalized, "gpt-6-sol"):
		return "gpt-6-sol"
	case normalized == "gpt-6-luna-max" || isKnownOpenAIModelVariant(normalized, "gpt-6-luna"):
		return "gpt-6-luna"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.6-sol"):
		return "gpt-5.6-sol"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.6-terra"):
		return "gpt-5.6-terra"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.6-luna"):
		return "gpt-5.6-luna"
	case normalized == "gpt-5.6":
		return "gpt-5.6-sol"
	case strings.HasPrefix(normalized, "gpt-5.6-"):
		suffix := strings.TrimPrefix(normalized, "gpt-5.6-")
		if suffix == "max" || IsKnownCodexModelSuffix(suffix) {
			return "gpt-5.6-sol"
		}
		return ""
	case isKnownOpenAIModelVariant(normalized, "gpt-5.5-pro"):
		return "gpt-5.5-pro"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.5"):
		return "gpt-5.5"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.4-mini"):
		return "gpt-5.4-mini"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.4-nano"):
		return "gpt-5.4-nano"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.4"):
		return "gpt-5.4"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.2"):
		return "gpt-5.2"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.3-codex-spark"):
		return "gpt-5.3-codex-spark"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.3-codex"):
		return "gpt-5.3-codex"
	case isKnownOpenAIModelVariant(normalized, "gpt-5.3"):
		return "gpt-5.3-codex"
	case strings.Contains(normalized, "codex"):
		return "gpt-5.3-codex"
	case isKnownOpenAIModelVariant(normalized, "gpt-5"):
		return "gpt-5.4"
	default:
		return ""
	}
}

func IsOpenAIGPT6FamilyVariant(normalized, family string) bool {
	return normalized == family+"-max" || isKnownOpenAIModelVariant(normalized, family)
}

func isKnownOpenAIModelVariant(normalized string, base string) bool {
	if normalized == base {
		return true
	}
	suffix, ok := strings.CutPrefix(normalized, base+"-")
	return ok && IsKnownCodexModelSuffix(suffix)
}

func IsOpenAIGPT6AstraModel(model string) bool {
	normalized := CanonicalizeOpenAIModelAliasSpelling(model)
	normalized = strings.TrimSuffix(normalized, "-openai-compact")
	return IsOpenAIGPT6FamilyVariant(normalized, "gpt-6-astra")
}

func IsOpenAIGPT61SolModel(model string) bool {
	normalized := CanonicalizeOpenAIModelAliasSpelling(model)
	normalized = strings.TrimSuffix(normalized, "-openai-compact")
	return IsOpenAIGPT6FamilyVariant(normalized, "gpt-6.1-sol")
}

func IsOpenAIGPT63Model(model string) bool {
	normalized := strings.TrimSuffix(CanonicalizeOpenAIModelAliasSpelling(model), "-openai-compact")
	return IsOpenAIGPT6FamilyVariant(normalized, "gpt-6.3-astra") || IsOpenAIGPT6FamilyVariant(normalized, "gpt-6.3-astra-healthcare")
}

func IsOpenAIGPT62Model(model string) bool {
	normalized := CanonicalizeOpenAIModelAliasSpelling(model)
	normalized = strings.TrimSuffix(normalized, "-openai-compact")
	return IsOpenAIGPT6FamilyVariant(normalized, "gpt-6.2-astra") || IsOpenAIGPT6FamilyVariant(normalized, "gpt-6.2-sol")
}

func IsOpenAIGPT6Model(model string) bool {
	normalized := CanonicalizeOpenAIModelAliasSpelling(model)
	normalized = strings.TrimSuffix(normalized, "-openai-compact")
	for _, family := range []string{"gpt-6.3-astra", "gpt-6.3-astra-healthcare", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6-astra", "gpt-6.1-sol", "gpt-6.1-terra", "gpt-6-sol", "gpt-6-luna"} {
		if IsOpenAIGPT6FamilyVariant(normalized, family) {
			return true
		}
	}
	return false
}

// isOpenAIGPT56Model 判断是否 GPT-5.6 系列模型；入参可为原始模型名
// （含大小写/路径/后缀变体）或已归一化的基名，两者均能正确识别。
func IsOpenAIGPT56Model(model string) bool {
	normalized := CanonicalizeOpenAIModelAliasSpelling(model)
	if normalized == "gpt-5.6" {
		return true
	}
	if suffix, ok := strings.CutPrefix(normalized, "gpt-5.6-"); ok && (suffix == "max" || IsKnownCodexModelSuffix(suffix)) {
		return true
	}
	for _, prefix := range []string{"gpt-5.6-sol", "gpt-5.6-terra", "gpt-5.6-luna"} {
		if normalized == prefix || strings.HasPrefix(normalized, prefix+"-") {
			return true
		}
	}
	return false
}
