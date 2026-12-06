package protocol

import (
	"time"
)

// OpenAIStreamDegradationSnapshot is runtime-only scheduling state. It is
// exposed to the admin API but never persisted into the account record.
type OpenAIStreamDegradationSnapshot struct {
	Degraded            bool
	Level               int
	ConsecutiveTimeouts int
	DegradedSince       time.Time
	LastTimeoutAt       time.Time
	NextProbeAt         time.Time
}
