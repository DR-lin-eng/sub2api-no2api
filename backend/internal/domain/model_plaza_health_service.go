package domain

import (
	"time"
)

// PlazaHealthStatus represents the passive health state of a group or model.
type PlazaHealthStatus string

// PlazaModelHealth is the passive health & performance summary for a single (group_id, model_key).
type PlazaModelHealth struct {
	Status        PlazaHealthStatus `json:"status"`
	SuccessRate   *float64          `json:"success_rate"`
	P50TTFTMs     *int              `json:"p50_ttft_ms"`
	P95TTFTMs     *int              `json:"p95_ttft_ms"`
	AvgTPS        *float64          `json:"avg_tps"`
	AvgDurationMs *int              `json:"avg_duration_ms"`
	SampleCount   int64             `json:"sample_count"`
	WindowUsed    string            `json:"window_used"`
	Buckets6h     string            `json:"buckets_6h"`
}

// PlazaGroupHealth is the passive health summary for a single group and its models.
type PlazaGroupHealth struct {
	Status          PlazaHealthStatus            `json:"status"`
	SuccessRate     *float64                     `json:"success_rate"`
	P50TTFTMs       *int                         `json:"p50_ttft_ms"`
	SampleCount     int64                        `json:"sample_count"`
	WindowUsed      string                       `json:"window_used"`
	DegradedModels  int                          `json:"degraded_models"`
	UnhealthyModels int                          `json:"unhealthy_models"`
	Buckets6h       string                       `json:"buckets_6h"`
	Models          map[string]*PlazaModelHealth `json:"models"`
}

// PlazaHealthSnapshot is an immutable point-in-time snapshot of passive health across all groups.
type PlazaHealthSnapshot struct {
	TrendUpdatedAt time.Time                   `json:"trend_updated_at"`
	UpdatedAt      time.Time                   `json:"updated_at"`
	Groups         map[int64]*PlazaGroupHealth `json:"groups"`
}

// ModelPlazaSuccessAggRow is one aggregated row from usage_logs over the 60m/15m windows.
type ModelPlazaSuccessAggRow struct {
	GroupID        int64
	ModelKey       string
	Succ15m        int64
	Succ60m        int64
	P50TTFT15m     *float64
	P95TTFT15m     *float64
	P50TTFT60m     *float64
	P95TTFT60m     *float64
	OutTok15m      int64
	GenMs15m       int64
	OutTok60m      int64
	GenMs60m       int64
	MediaAvgDur60m *float64
}

// ModelPlazaFailureAggRow is one aggregated row from ops_error_logs over the 60m/15m windows.
type ModelPlazaFailureAggRow struct {
	GroupID  int64
	ModelKey string
	Fail15m  int64
	Fail60m  int64
}

// ModelPlazaBucketRow is one 30-minute bucket count for (group_id, model_key) over the last 6 hours.
type ModelPlazaBucketRow struct {
	GroupID      int64
	ModelKey     string
	BucketIndex  int
	SuccessCount int64
	FailureCount int64
}
