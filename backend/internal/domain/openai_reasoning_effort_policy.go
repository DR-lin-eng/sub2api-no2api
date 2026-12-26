package domain

import (
	"strings"
)

var reasoningEffortSeparatorReplacer = strings.NewReplacer("-", "", "_", "", " ", "")

// NormalizeMaxReasoningEffort validates and canonicalizes a group policy value.
// Empty means that the group does not impose a ceiling.
func NormalizeMaxReasoningEffort(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	value = strings.ToLower(value)
	value = reasoningEffortSeparatorReplacer.Replace(value)
	switch value {
	case "":
		return ""
	case "minimal":
		return "minimal"
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high":
		return "high"
	case "xhigh", "extrahigh":
		return "xhigh"
	case "max":
		return "max"
	default:
		return ""
	}
}

// ReasoningEffortsEqual compares recorded values, including non-ceiling
// labels such as "persistent" and "none", without treating both as empty.
func ReasoningEffortsEqual(a, b string) bool {
	if strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) {
		return true
	}
	left := NormalizeMaxReasoningEffort(a)
	return left != "" && left == NormalizeMaxReasoningEffort(b)
}
