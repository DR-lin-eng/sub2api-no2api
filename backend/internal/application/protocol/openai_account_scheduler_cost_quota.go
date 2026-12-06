package protocol

import (
	"fmt"
	"math"
	"slices"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type OpenAIUpstreamCostSample struct {
	target    int
	AccountID int64   `json:"-" yaml:"-"`
	Rate      float64 `json:"-" yaml:"-"`
	Factor    float64 `json:"-" yaml:"-"`
}

func ApplyOpenAIUpstreamCostFactors(candidates []OpenAIAccountCandidateScore, now time.Time, ratePolicy OpenAISchedulingRatePolicy) bool {
	samples := make([]OpenAIUpstreamCostSample, 0, len(candidates))
	eligibleCount := 0
	for i := range candidates {
		candidate := &candidates[i]
		candidate.UpstreamCostFactor = appsettings.OpenAIUpstreamCostNeutralFactor
		account := candidate.Account
		if account == nil || (!account.IsOpenAIApiKey() && !account.IsOpenAIOAuth()) {
			continue
		}
		eligibleCount++
		if rate, ok := OpenAISchedulingRate(account, now, ratePolicy); ok {
			samples = append(samples, OpenAIUpstreamCostSample{target: i, Rate: rate})
		}
	}
	if !NormalizeOpenAIUpstreamCostSamples(samples, eligibleCount) {
		return false
	}
	for _, sample := range samples {
		candidates[sample.target].UpstreamCostFactor = sample.Factor
	}
	return true
}

func NormalizeOpenAIUpstreamCostSamples(samples []OpenAIUpstreamCostSample, eligibleCount int) bool {
	if len(samples) < 2 || eligibleCount == 0 {
		return false
	}
	allEqual := true
	for i, sample := range samples {
		if i > 0 && sample.Rate != samples[0].Rate {
			allEqual = false
		}
	}
	if allEqual {
		return false
	}

	slices.SortFunc(samples, func(a, b OpenAIUpstreamCostSample) int {
		switch {
		case a.Rate < b.Rate:
			return -1
		case a.Rate > b.Rate:
			return 1
		default:
			return 0
		}
	})
	positiveStart := 0
	for positiveStart < len(samples) && samples[positiveStart].Rate <= 0 {
		positiveStart++
	}
	positiveCount := len(samples) - positiveStart
	if positiveCount == 0 {
		return false
	}
	middle := positiveStart + positiveCount/2
	center := samples[middle].Rate
	if positiveCount%2 == 0 {
		center = math.Exp((math.Log(samples[middle-1].Rate) + math.Log(samples[middle].Rate)) / 2)
	}
	if center <= 0 || math.IsNaN(center) || math.IsInf(center, 0) {
		return false
	}

	coverage := float64(len(samples)) / float64(eligibleCount)
	hasSignal := false
	for i := range samples {
		sample := &samples[i]
		rawFactor := 1.0
		if sample.Rate > 0 {
			rawFactor = 1 / (1 + sample.Rate/center)
		}
		sample.Factor = Clamp01(appsettings.OpenAIUpstreamCostNeutralFactor + coverage*(rawFactor-appsettings.OpenAIUpstreamCostNeutralFactor))
		hasSignal = hasSignal || sample.Factor != appsettings.OpenAIUpstreamCostNeutralFactor
	}
	return hasSignal
}

// openAISchedulingRatePolicy 是调度成本信号的倍率来源；两个开关默认关闭，保持
// “OAuth 用参考倍率、API Key 只用有效新鲜探测倍率”的既有选择行为。
type OpenAISchedulingRatePolicy struct {
	OauthMultiplier     float64 `json:"-" yaml:"-"`
	OauthUseAccountRate bool    `json:"-" yaml:"-"`
	AccountRateFallback bool    `json:"-" yaml:"-"`
}

func DefaultOpenAISchedulingRatePolicy() OpenAISchedulingRatePolicy {
	return OpenAISchedulingRatePolicy{OauthMultiplier: appsettings.DefaultOpenAIOAuthSchedulingRateMultiplier}
}

func OpenAISchedulingRate(account *domain.Account, now time.Time, ratePolicy OpenAISchedulingRatePolicy) (float64, bool) {
	if account == nil {
		return 0, false
	}
	if account.IsOpenAIOAuth() {
		if ratePolicy.OauthUseAccountRate {
			return account.BillingRateMultiplier(), true
		}
		return ratePolicy.OauthMultiplier, true
	}
	if rate, ok := OpenAIFreshUpstreamBillingRate(account, now); ok {
		return rate, true
	}
	if ratePolicy.AccountRateFallback && account.IsOpenAIApiKey() {
		return account.BillingRateMultiplier(), true
	}
	return 0, false
}

func OpenAIFreshUpstreamBillingRate(account *domain.Account, now time.Time) (float64, bool) {
	if !IsUpstreamBillingProbeAccount(account) {
		return 0, false
	}
	snapshot, ok := readOpenAIUpstreamBillingScheduleSnapshot(account.Extra)
	if !ok || (snapshot.status != UpstreamBillingProbeStatusOK && snapshot.status != UpstreamBillingProbeStatusFailed) ||
		!snapshot.hasReceivedAt || snapshot.receivedAt.IsZero() {
		return 0, false
	}
	receivedAt := snapshot.receivedAt
	freshUntil := snapshot.freshUntil
	hasFreshUntil := snapshot.hasFreshUntil
	if !hasFreshUntil && snapshot.status == UpstreamBillingProbeStatusOK {
		interval := snapshot.nextProbeAt.Sub(receivedAt)
		if interval > 0 {
			freshUntil = receivedAt.Add(2 * interval)
			hasFreshUntil = true
		}
	}
	if !hasFreshUntil || !freshUntil.After(receivedAt) || now.Before(receivedAt) || now.After(freshUntil) {
		return 0, false
	}
	return UpstreamBillingRateAt(snapshot.data, now)
}

type openAIUpstreamBillingScheduleSnapshot struct {
	status        string
	data          map[string]any
	receivedAt    time.Time
	freshUntil    time.Time
	nextProbeAt   time.Time
	hasReceivedAt bool
	hasFreshUntil bool
}

func readOpenAIUpstreamBillingScheduleSnapshot(extra map[string]any) (openAIUpstreamBillingScheduleSnapshot, bool) {
	if extra == nil {
		return openAIUpstreamBillingScheduleSnapshot{}, false
	}
	value, ok := extra[appsettings.UpstreamBillingProbeExtraKey]
	if !ok || value == nil {
		return openAIUpstreamBillingScheduleSnapshot{}, false
	}

	switch snapshot := value.(type) {
	case *UpstreamBillingProbeSnapshot:
		return readTypedOpenAIUpstreamBillingScheduleSnapshot(snapshot)
	case UpstreamBillingProbeSnapshot:
		return readTypedOpenAIUpstreamBillingScheduleSnapshot(&snapshot)
	case map[string]any:
		status, _ := snapshot["status"].(string)
		if status == "" {
			return openAIUpstreamBillingScheduleSnapshot{}, false
		}
		data, _ := snapshot["data"].(map[string]any)
		result := openAIUpstreamBillingScheduleSnapshot{status: status, data: data}
		var valid bool
		result.receivedAt, result.hasReceivedAt, valid = parseOpenAIUpstreamBillingScheduleTime(snapshot["received_at"])
		if !valid {
			return openAIUpstreamBillingScheduleSnapshot{}, false
		}
		result.freshUntil, result.hasFreshUntil, valid = parseOpenAIUpstreamBillingScheduleTime(snapshot["fresh_until"])
		if !valid {
			return openAIUpstreamBillingScheduleSnapshot{}, false
		}
		result.nextProbeAt, _, valid = parseOpenAIUpstreamBillingScheduleTime(snapshot["next_probe_at"])
		if !valid {
			return openAIUpstreamBillingScheduleSnapshot{}, false
		}
		return result, true
	default:
		return openAIUpstreamBillingScheduleSnapshot{}, false
	}
}

func readTypedOpenAIUpstreamBillingScheduleSnapshot(snapshot *UpstreamBillingProbeSnapshot) (openAIUpstreamBillingScheduleSnapshot, bool) {
	if snapshot == nil || snapshot.Status == "" {
		return openAIUpstreamBillingScheduleSnapshot{}, false
	}
	result := openAIUpstreamBillingScheduleSnapshot{
		status:      snapshot.Status,
		data:        snapshot.Data,
		nextProbeAt: snapshot.NextProbeAt,
	}
	if snapshot.ReceivedAt != nil {
		result.receivedAt = *snapshot.ReceivedAt
		result.hasReceivedAt = true
	}
	if snapshot.FreshUntil != nil {
		result.freshUntil = *snapshot.FreshUntil
		result.hasFreshUntil = true
	}
	return result, true
}

func parseOpenAIUpstreamBillingScheduleTime(value any) (parsedTime time.Time, present bool, valid bool) {
	switch parsed := value.(type) {
	case nil:
		return time.Time{}, false, true
	case time.Time:
		return parsed, true, true
	case *time.Time:
		if parsed == nil {
			return time.Time{}, false, true
		}
		return *parsed, true, true
	case string:
		result, err := time.Parse(time.RFC3339Nano, parsed)
		return result, true, err == nil
	default:
		return time.Time{}, true, false
	}
}

func OpenAIQuotaHeadroomFactor(account *domain.Account, now time.Time) float64 {
	if account == nil || len(account.Extra) == 0 || openAIQuotaHeadroomSnapshotStale(account.Extra, now) {
		return appsettings.OpenAIQuotaHeadroomNeutralFactor
	}
	window5h, window7d := openAICanonicalQuotaWindows(account.Extra, now)
	if !window7d.hasUsed || window7d.reset {
		return appsettings.OpenAIQuotaHeadroomNeutralFactor
	}

	factor := 1 - Clamp01(window7d.usedPercent/100)
	if window5h.hasUsed && !window5h.reset {
		remaining := 1 - Clamp01(window5h.usedPercent/100)
		if remaining < appsettings.OpenAIQuotaHeadroomSecondaryLowRemain {
			factor *= appsettings.OpenAIQuotaHeadroomNeutralFactor
		}
	}
	return factor
}

type openAICanonicalQuotaWindow struct {
	usedPercent float64
	hasUsed     bool
	reset       bool
}

func openAICanonicalQuotaWindows(extra map[string]any, now time.Time) (window5h, window7d openAICanonicalQuotaWindow) {
	if used, ok := ResolveAccountExtraNumber(extra, "codex_5h_used_percent"); ok {
		window5h = openAICanonicalQuotaWindow{usedPercent: used, hasUsed: true, reset: OpenAIQuotaWindowReset(extra, "5h", now)}
	}
	if used, ok := ResolveAccountExtraNumber(extra, "codex_7d_used_percent"); ok {
		window7d = openAICanonicalQuotaWindow{usedPercent: used, hasUsed: true, reset: OpenAIQuotaWindowReset(extra, "7d", now)}
	}
	if window5h.hasUsed && window7d.hasUsed {
		return window5h, window7d
	}

	snapshot := &OpenAICodexUsageSnapshot{}
	if used, ok := ResolveAccountExtraNumber(extra, "codex_primary_used_percent"); ok {
		snapshot.PrimaryUsedPercent = &used
	}
	if used, ok := ResolveAccountExtraNumber(extra, "codex_secondary_used_percent"); ok {
		snapshot.SecondaryUsedPercent = &used
	}
	if minutes := domain.ParseExtraInt(extra["codex_primary_window_minutes"]); minutes > 0 {
		snapshot.PrimaryWindowMinutes = &minutes
	}
	if minutes := domain.ParseExtraInt(extra["codex_secondary_window_minutes"]); minutes > 0 {
		snapshot.SecondaryWindowMinutes = &minutes
	}
	normalized := snapshot.Normalize()
	if normalized == nil {
		return window5h, window7d
	}
	fromRaw := func(used *float64) openAICanonicalQuotaWindow {
		if used == nil {
			return openAICanonicalQuotaWindow{}
		}
		window := "secondary"
		if used == snapshot.PrimaryUsedPercent {
			window = "primary"
		}
		return openAICanonicalQuotaWindow{usedPercent: *used, hasUsed: true, reset: OpenAIQuotaWindowReset(extra, window, now)}
	}
	if !window5h.hasUsed {
		window5h = fromRaw(normalized.Used5hPercent)
	}
	if !window7d.hasUsed {
		window7d = fromRaw(normalized.Used7dPercent)
	}
	return window5h, window7d
}

func OpenAISchedulingResetWindowEnd(account *domain.Account, now time.Time) (time.Time, bool) {
	if account == nil {
		return time.Time{}, false
	}
	if end, ok := OpenAICodexWindowResetAt(account.Extra, "5h"); ok && now.Before(end) {
		return end, true
	}
	if end := account.SessionWindowEnd; end != nil && now.Before(*end) {
		return *end, true
	}
	return time.Time{}, false
}

func openAIQuotaHeadroomSnapshotStale(extra map[string]any, now time.Time) bool {
	updatedRaw, ok := extra["codex_usage_updated_at"]
	if !ok {
		return true
	}
	updatedAt, err := ParseTime(fmt.Sprint(updatedRaw))
	if err != nil {
		return true
	}
	return now.Sub(updatedAt) >= appsettings.OpenAIQuotaHeadroomSnapshotStaleAfter
}

func Clamp01(value float64) float64 {
	switch {
	case value < 0:
		return 0
	case value > 1:
		return 1
	default:
		return value
	}
}
