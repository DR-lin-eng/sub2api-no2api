package domain

import (
	"time"
)

type AccountQualityRun struct {
	ID           string
	AccountID    int64
	Model        string
	Effort       string
	Status       string
	Label        string
	Confidence   float64
	StartedAt    time.Time
	FinishedAt   time.Time
	LatencyMs    int64
	ModelVersion string
	PNG          []byte
	WebP         []byte
	Error        string
	Details      AccountQualityProbeDetails
	HasPreview   bool
}
