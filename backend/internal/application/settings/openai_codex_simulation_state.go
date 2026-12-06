package settings

import (
	"time"
)

const (
	CodexSimulationStatePrefix      = "codex:simulation:v1:"
	CodexSimulationStateMaxEntries  = 65536
	CodexSimulationCleanupInterval  = time.Minute
	CodexSimulationCleanupScanLimit = 512
	CodexSimulationDefaultStateTTL  = 7 * 24 * time.Hour
)
