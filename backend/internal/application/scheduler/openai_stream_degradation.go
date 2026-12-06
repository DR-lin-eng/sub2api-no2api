package scheduler

import (
	"time"
)

const (
	OpenAIStreamDegradationMaxLevel   = 4
	OpenAIStreamDegradationMaxEntries = 10000
	OpenAIStreamDegradationTrimBatch  = 1000
	OpenAIStreamProbeLeasePadding     = 5 * time.Second
	OpenAIStreamCandidateTierProbe    = 0
	OpenAIStreamCandidateTierHealthy  = 1
	OpenAIStreamCandidateTierDegraded = 2
)
