package routing

import (
	"fmt"
	"math"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

const maxReasoningEffortBillingMultiplier = 1000

// reasoningEffortBillingKeys are the normalized efforts a channel price can
// scale. "none" is not billable separately: usage extraction records it as an
// absent effort, which always bills 1x.
var reasoningEffortBillingKeys = map[string]struct{}{
	"minimal": {}, "low": {}, "medium": {}, "high": {}, "xhigh": {}, "max": {},
}

func ValidateReasoningEffortMultipliers(multipliers map[string]float64) error {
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
