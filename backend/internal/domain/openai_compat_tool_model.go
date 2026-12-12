package domain

import (
	"strings"
)

func ResponsesToolModelBase(model string) string {
	if !strings.Contains(model, "6.1") && !strings.Contains(model, "6.2") && !strings.Contains(model, "6.3") {
		return ""
	}
	switch base := NormalizeKnownOpenAICodexModel(model); base {
	case "gpt-6.3-astra", "gpt-6.3-astra-healthcare", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-sol", "gpt-6.1-terra":
		return base
	}
	return ""
}
