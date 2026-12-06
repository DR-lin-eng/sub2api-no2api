package domain

import (
	"time"
)

type GeminiQuota struct {
	// SharedRPD is a shared requests-per-day pool across models.
	// When SharedRPD > 0, callers should treat ProRPD/FlashRPD as not applicable for daily quota checks.
	SharedRPD int64 `json:"shared_rpd,omitempty"`
	// SharedRPM is a shared requests-per-minute pool across models.
	// When SharedRPM > 0, callers should treat ProRPM/FlashRPM as not applicable for minute quota checks.
	SharedRPM int64 `json:"shared_rpm,omitempty"`

	// Per-model quotas (AI Studio / API key).
	// A value of -1 means "unlimited" (pay-as-you-go).
	ProRPD   int64 `json:"pro_rpd,omitempty"`
	ProRPM   int64 `json:"pro_rpm,omitempty"`
	FlashRPD int64 `json:"flash_rpd,omitempty"`
	FlashRPM int64 `json:"flash_rpm,omitempty"`
}

type GeminiTierPolicy struct {
	Quota    GeminiQuota
	Cooldown time.Duration
}

type GeminiUsageTotals struct {
	ProRequests   int64
	FlashRequests int64
	ProTokens     int64
	FlashTokens   int64
	ProCost       float64
	FlashCost     float64
}
