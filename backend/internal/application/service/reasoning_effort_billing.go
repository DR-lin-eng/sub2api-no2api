package service

import (
	"fmt"
	"math"
	"strings"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

const maxReasoningEffortBillingMultiplier = 1000

// reasoningEffortBillingKeys are the normalized efforts a channel price can
// scale. "none" is kept distinct from an absent effort, which always bills 1x.
var reasoningEffortBillingKeys = map[string]struct{}{
	"none": {}, "minimal": {}, "low": {}, "medium": {}, "high": {}, "xhigh": {}, "max": {},
}

func normalizeReasoningEffortBillingKey(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "none" {
		return value
	}
	return NormalizeMaxReasoningEffort(value)
}

// reasoningEffortBillingMultiplier returns the configured multiplier for the
// final forwarded effort. Unknown, absent or invalid values bill at 1x.
func reasoningEffortBillingMultiplier(effort string, multipliers map[string]float64) float64 {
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

func validateReasoningEffortMultipliers(multipliers map[string]float64) error {
	for effort, multiplier := range multipliers {
		if _, ok := reasoningEffortBillingKeys[effort]; !ok {
			return infraerrors.BadRequest("INVALID_REASONING_EFFORT_MULTIPLIER", fmt.Sprintf("unsupported reasoning effort %q", effort))
		}
		if multiplier <= 0 || multiplier > maxReasoningEffortBillingMultiplier || math.IsNaN(multiplier) || math.IsInf(multiplier, 0) {
			return infraerrors.BadRequest("INVALID_REASONING_EFFORT_MULTIPLIER", fmt.Sprintf("reasoning_effort_multipliers.%s must be > 0 and <= %d", effort, maxReasoningEffortBillingMultiplier))
		}
	}
	return nil
}

func openAIBillingReasoningEffort(result *OpenAIForwardResult) string {
	if result == nil || result.ReasoningEffort == nil {
		return ""
	}
	return *result.ReasoningEffort
}
