package domain

import "strings"

func IsGPTImage26Model(model string) bool {
	normalized := strings.ToLower(strings.TrimSpace(model))
	return normalized == "gpt-image-2.6" || strings.HasPrefix(normalized, "gpt-image-2.6-")
}
