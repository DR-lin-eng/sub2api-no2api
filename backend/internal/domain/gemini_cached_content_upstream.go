package domain

import (
	"time"
)

const (
	GeminiCachedContentResponseMaxBytes = 4 << 20
	GeminiCachedContentUpstreamTimeout  = 5 * time.Minute
)
