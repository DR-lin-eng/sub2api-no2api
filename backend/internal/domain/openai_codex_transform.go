package domain

import (
	"strings"
)

var CodexModelMap = map[string]string{
	"gpt-6.3-astra":            "gpt-6.3-astra",
	"gpt-6.3-astra-healthcare": "gpt-6.3-astra-healthcare",
	"gpt-6.2-astra":            "gpt-6.2-astra",
	"gpt-6.2-sol":              "gpt-6.2-sol",
	"gpt-6-astra":              "gpt-6-astra",
	"gpt-6.1-sol":              "gpt-6.1-sol",
	"gpt-6.1-terra":            "gpt-6.1-terra",
	"gpt-6-sol":                "gpt-6-sol",
	"gpt-6-luna":               "gpt-6-luna",
	"gpt-5.6-sol":              "gpt-5.6-sol",
	"gpt-5.6-terra":            "gpt-5.6-terra",
	"gpt-5.6-luna":             "gpt-5.6-luna",
	"gpt-5.5":                  "gpt-5.5",
	"gpt-5.5-pro":              "gpt-5.5-pro",
	"codex-auto-review":        "codex-auto-review",
	"gpt-5.4":                  "gpt-5.4",
	"gpt-5.4-mini":             "gpt-5.4-mini",
	"gpt-5.4-none":             "gpt-5.4",
	"gpt-5.4-low":              "gpt-5.4",
	"gpt-5.4-medium":           "gpt-5.4",
	"gpt-5.4-high":             "gpt-5.4",
	"gpt-5.4-xhigh":            "gpt-5.4",
	"gpt-5.4-chat-latest":      "gpt-5.4",
	"gpt-5.3":                  "gpt-5.3-codex",
	"gpt-5.3-none":             "gpt-5.3-codex",
	"gpt-5.3-low":              "gpt-5.3-codex",
	"gpt-5.3-medium":           "gpt-5.3-codex",
	"gpt-5.3-high":             "gpt-5.3-codex",
	"gpt-5.3-xhigh":            "gpt-5.3-codex",
	"gpt-5.3-codex":            "gpt-5.3-codex",
	"gpt-5.3-codex-spark":      "gpt-5.3-codex-spark",
	"gpt-5.3-codex-low":        "gpt-5.3-codex",
	"gpt-5.3-codex-medium":     "gpt-5.3-codex",
	"gpt-5.3-codex-high":       "gpt-5.3-codex",
	"gpt-5.3-codex-xhigh":      "gpt-5.3-codex",
	"gpt-5.2":                  "gpt-5.2",
	"gpt-5.2-none":             "gpt-5.2",
	"gpt-5.2-low":              "gpt-5.2",
	"gpt-5.2-medium":           "gpt-5.2",
	"gpt-5.2-high":             "gpt-5.2",
	"gpt-5.2-xhigh":            "gpt-5.2",
	"gpt-5":                    "gpt-5.4",
	"gpt-5-mini":               "gpt-5.4",
	"gpt-5-nano":               "gpt-5.4",
	"gpt-5.1":                  "gpt-5.4",
	"gpt-5.1-codex":            "gpt-5.3-codex",
	"gpt-5.1-codex-max":        "gpt-5.3-codex",
	"gpt-5.1-codex-mini":       "gpt-5.3-codex",
	"gpt-5.2-codex":            "gpt-5.2",
	"codex-mini-latest":        "gpt-5.3-codex",
	"gpt-5-codex":              "gpt-5.3-codex",
}

var codexVersionModelPrefixes = []struct {
	prefix string
	target string
}{
	{prefix: "gpt-6.3-astra-healthcare", target: "gpt-6.3-astra-healthcare"},
	{prefix: "gpt-6.3-astra", target: "gpt-6.3-astra"},
	{prefix: "gpt-6.2-astra", target: "gpt-6.2-astra"},
	{prefix: "gpt-6.2-sol", target: "gpt-6.2-sol"},
	{prefix: "gpt-6-astra", target: "gpt-6-astra"},
	{prefix: "gpt-6.1-sol", target: "gpt-6.1-sol"},
	{prefix: "gpt-6.1-terra", target: "gpt-6.1-terra"},
	{prefix: "gpt-6-sol", target: "gpt-6-sol"},
	{prefix: "gpt-6-luna", target: "gpt-6-luna"},
	{prefix: "gpt-5.6-sol", target: "gpt-5.6-sol"},
	{prefix: "gpt-5.6-terra", target: "gpt-5.6-terra"},
	{prefix: "gpt-5.6-luna", target: "gpt-5.6-luna"},
	{prefix: "gpt-5.3-codex-spark", target: "gpt-5.3-codex-spark"},
	{prefix: "gpt-5.3-codex", target: "gpt-5.3-codex"},
	{prefix: "gpt-5.4-mini", target: "gpt-5.4-mini"},
	{prefix: "gpt-5.4-nano", target: "gpt-5.4-nano"},
	{prefix: "gpt-5.5-pro", target: "gpt-5.5-pro"},
	{prefix: "gpt-5.5", target: "gpt-5.5"},
	{prefix: "gpt-5.4", target: "gpt-5.4"},
	{prefix: "gpt-5.2", target: "gpt-5.2"},
}

func NormalizeCodexModel(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return "gpt-5.4"
	}
	if mapped, ok := normalizeKnownCodexModel(model); ok {
		return mapped
	}
	return model
}

func normalizeKnownCodexModel(model string) (string, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return "", false
	}
	if IsOpenAIImageGenerationModel(model) {
		return model, true
	}

	modelID := LastOpenAIModelSegment(model)

	if normalized := CanonicalizeOpenAIModelAliasSpelling(modelID); normalized != "" {
		modelID = normalized
	}
	if mapped := NormalizeKnownOpenAICodexModel(modelID); mapped != "" {
		return mapped, true
	}
	key := codexModelLookupKey(modelID)
	if key == "" {
		return "", false
	}
	if mapped := getNormalizedCodexModel(key); mapped != "" {
		return mapped, true
	}
	for _, item := range codexVersionModelPrefixes {
		if key == item.prefix {
			return item.target, true
		}
		suffix, ok := strings.CutPrefix(key, item.prefix+"-")
		if ok && IsKnownCodexModelSuffix(suffix) {
			return item.target, true
		}
	}
	return "", false
}

func codexModelLookupKey(modelID string) string {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return ""
	}
	if strings.Contains(modelID, "/") {
		parts := strings.Split(modelID, "/")
		modelID = parts[len(parts)-1]
	}
	return strings.ToLower(strings.Join(strings.Fields(modelID), "-"))
}

func IsKnownCodexModelSuffix(suffix string) bool {
	switch suffix {
	case "none", "minimal", "low", "medium", "high", "xhigh":
		return true
	}
	return isCodexDateSuffix(suffix)
}

func isCodexDateSuffix(suffix string) bool {
	parts := strings.Split(suffix, "-")
	if len(parts) != 3 || len(parts[0]) != 4 || len(parts[1]) != 2 || len(parts[2]) != 2 {
		return false
	}
	for _, part := range parts {
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func NormalizeOpenAIModelForUpstream(account *Account, model string) string {
	if account == nil || account.Type == AccountTypeOAuth {
		if strings.Contains(model, "6.3") && ResponsesToolModelBase(model) == "gpt-6.3-astra" {
			return NormalizeOpenAICompatRequestedModel(model)
		}
		return NormalizeCodexModel(model)
	}
	model = strings.TrimSpace(model)
	if account.Platform == PlatformDeepseek {
		return NormalizeClaudeCodeLongContextModel(model)
	}
	return model
}

func getNormalizedCodexModel(modelID string) string {
	key := codexModelLookupKey(modelID)
	if key == "" {
		return ""
	}
	if mapped, ok := CodexModelMap[key]; ok {
		return mapped
	}
	return ""
}
