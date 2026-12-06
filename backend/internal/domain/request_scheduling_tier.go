package domain

// RequestSchedulingTier controls request admission order when priority
// admission is enabled. Lower numeric values represent higher priority.
type RequestSchedulingTier int16

const (
	RequestSchedulingTierPriority RequestSchedulingTier = 0
	RequestSchedulingTierNormal   RequestSchedulingTier = 1
	RequestSchedulingTierLow      RequestSchedulingTier = 2
)

func (t RequestSchedulingTier) Valid() bool {
	return t >= RequestSchedulingTierPriority && t <= RequestSchedulingTierLow
}
