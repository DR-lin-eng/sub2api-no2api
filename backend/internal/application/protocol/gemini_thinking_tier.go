package protocol

import "strings"

var geminiThinkingTierSuffixes = []string{"-minimal", "-low", "-medium", "-high", "-xhigh", "-max", "-tiered"}

// TrimGeminiThinkingTierSuffix removes one nonempty thinking tier suffix.
func TrimGeminiThinkingTierSuffix(model string) (string, bool) {
	lower := strings.ToLower(model)
	for _, suffix := range geminiThinkingTierSuffixes {
		if strings.HasSuffix(lower, suffix) && len(model) > len(suffix) {
			return model[:len(model)-len(suffix)], true
		}
	}
	return model, false
}
