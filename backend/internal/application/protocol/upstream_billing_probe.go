package protocol

import (
	"math"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const (
	UpstreamBillingProbeStatusOK          = "ok"
	UpstreamBillingProbeStatusUnsupported = "unsupported"
	UpstreamBillingProbeStatusFailed      = "failed"
)

// UpstreamBillingProbeSnapshot is persisted in accounts.extra. Data is kept as
// a sanitized map so future response fields do not require a database change.
type UpstreamBillingProbeSnapshot struct {
	Status               string         `json:"status"`
	Data                 map[string]any `json:"data,omitempty"`
	ReceivedAt           *time.Time     `json:"received_at,omitempty"`
	FreshUntil           *time.Time     `json:"fresh_until,omitempty"`
	LastAttemptAt        time.Time      `json:"last_attempt_at"`
	NextProbeAt          time.Time      `json:"next_probe_at"`
	NextProbeUnix        int64          `json:"next_probe_unix,omitempty"`
	FailureCount         int            `json:"failure_count,omitempty"`
	HTTPStatus           int            `json:"http_status,omitempty"`
	LastError            string         `json:"last_error,omitempty"`
	SyncedRateMultiplier *float64       `json:"synced_rate_multiplier,omitempty"`
	// GroupSync is written to accounts.name/notes with the snapshot and is not persisted in extra.
	GroupSync *domain.BillingGroupInfo `json:"-"`
}

func UpstreamBillingRateAt(data map[string]any, now time.Time) (float64, bool) {
	if scope, _ := data["billing_scope"].(string); scope != "token" {
		return 0, false
	}
	base, ok := ResolveAccountExtraNumber(data, "resolved_rate_multiplier")
	if !ok || base < 0 || math.IsNaN(base) || math.IsInf(base, 0) {
		return 0, false
	}
	appliedPeak, ok := UpstreamBillingPeakMultiplierAt(data, now)
	if !ok {
		return 0, false
	}
	base *= appliedPeak
	if math.IsNaN(base) || math.IsInf(base, 0) {
		return 0, false
	}
	return base, true
}

func UpstreamBillingPeakMultiplierAt(data map[string]any, now time.Time) (float64, bool) {
	peakEnabled, ok := data["peak_rate_enabled"].(bool)
	if !ok {
		return 0, false
	}
	if !peakEnabled {
		return 1, true
	}

	start, startOK := data["peak_start"].(string)
	end, endOK := data["peak_end"].(string)
	timezoneName, timezoneOK := data["timezone"].(string)
	peakMultiplier, multiplierOK := ResolveAccountExtraNumber(data, "peak_rate_multiplier")
	startMinute, validStart := domain.ParseMinutes(start)
	endMinute, validEnd := domain.ParseMinutes(end)
	if !startOK || !endOK || !timezoneOK || !multiplierOK || !validStart || !validEnd ||
		startMinute >= endMinute || peakMultiplier < 0 || math.IsNaN(peakMultiplier) || math.IsInf(peakMultiplier, 0) {
		return 0, false
	}
	location, err := time.LoadLocation(timezoneName)
	if err != nil {
		return 0, false
	}

	local := now.In(location)
	minute := local.Hour()*60 + local.Minute()
	if minute >= startMinute && minute < endMinute {
		return peakMultiplier, true
	}
	return 1, true
}

// IsUpstreamBillingProbeIdentity limits probe and rate-sync semantics to the
// explicitly supported API-key platforms so future platforms do not inherit
// periodic outbound probing by accident.
func IsUpstreamBillingProbeIdentity(platform, accountType string) bool {
	if platform == domain.PlatformTypeSafe {
		return accountType == domain.AccountTypeAPIKey
	}
	if accountType != domain.AccountTypeAPIKey {
		return false
	}
	switch platform {
	case domain.PlatformOpenAI, domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformAntigravity, domain.PlatformGrok:
		return true
	default:
		return false
	}
}

func IsUpstreamBillingProbeAccount(account *domain.Account) bool {
	return account != nil && IsUpstreamBillingProbeIdentity(account.Platform, account.Type)
}
