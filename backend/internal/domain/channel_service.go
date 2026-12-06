package domain

import (
	"strings"
)

// normalizeChannelPricingModelName makes Anthropic's dot and hyphen spelling
// differences equivalent in channel pricing cache keys.
func NormalizeChannelPricingModelName(model string) string {
	model = strings.ToLower(strings.TrimSpace(model))
	if strings.HasPrefix(model, "claude-") {
		model = strings.ReplaceAll(model, ".", "-")
	}
	return model
}
