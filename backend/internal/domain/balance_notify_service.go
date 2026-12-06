package domain

import (
	"time"
)

const (
	EmailSendTimeout = 30 * time.Second

	// Threshold type values
	ThresholdTypeFixed      = "fixed"
	ThresholdTypePercentage = "percentage"

	// Quota dimension labels
	QuotaDimDaily  = "daily"
	QuotaDimWeekly = "weekly"
	QuotaDimTotal  = "total"

	DefaultSiteName = "Sub2API"
)
