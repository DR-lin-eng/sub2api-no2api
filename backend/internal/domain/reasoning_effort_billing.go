package domain

import (
	"math"
	"strings"
)

func normalizeReasoningEffortBillingKey(raw string) string {
	return NormalizeMaxReasoningEffort(strings.ToLower(strings.TrimSpace(raw)))
}

// reasoningEffortBillingMultiplier returns the configured multiplier for the
// final forwarded effort. Unknown, absent or invalid values bill at 1x.
func ReasoningEffortBillingMultiplier(effort string, multipliers map[string]float64) float64 {
	if len(multipliers) == 0 {
		return 1
	}
	key := normalizeReasoningEffortBillingKey(effort)
	if key == "" {
		return 1
	}
	multiplier, ok := multipliers[key]
	if !ok || multiplier <= 0 || math.IsNaN(multiplier) || math.IsInf(multiplier, 0) {
		return 1
	}
	return multiplier
}
