package settings

import (
	"time"
)

const (
	OpenAIQuotaHeadroomNeutralFactor           = 0.5
	OpenAIQuotaHeadroomSecondaryLowRemain      = 0.10
	OpenAIQuotaHeadroomSnapshotStaleAfter      = 8 * time.Hour
	OpenAIUpstreamCostNeutralFactor            = 0.5
	DefaultOpenAIOAuthSchedulingRateMultiplier = 1.0
)
