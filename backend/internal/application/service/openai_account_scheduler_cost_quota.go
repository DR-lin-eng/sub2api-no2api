package service

import (
	"fmt"
	"math"
	"slices"
	"time"
)

const (
	openAIQuotaHeadroomNeutralFactor           = 0.5
	openAIQuotaHeadroomSecondaryLowRemain      = 0.10
	openAIQuotaHeadroomSnapshotStaleAfter      = 8 * time.Hour
	openAIUpstreamCostNeutralFactor            = 0.5
	defaultOpenAIOAuthSchedulingRateMultiplier = 1.0
)

type openAIUpstreamCostSample struct {
	target    int
	accountID int64
	rate      float64
	factor    float64
}

func openAIUpstreamCostFactors(accounts []*Account, now time.Time, ratePolicy openAISchedulingRatePolicy) map[int64]float64 {
	factors := make(map[int64]float64, len(accounts))
	samples := make([]openAIUpstreamCostSample, 0, len(accounts))
	eligibleCount := 0
	for _, account := range accounts {
		if account == nil {
			continue
		}
		factors[account.ID] = openAIUpstreamCostNeutralFactor
		if !account.IsOpenAIApiKey() && !account.IsOpenAIOAuth() {
			continue
		}
		eligibleCount++
		if rate, ok := openAISchedulingRate(account, now, ratePolicy); ok {
			samples = append(samples, openAIUpstreamCostSample{accountID: account.ID, rate: rate})
		}
	}
	if normalizeOpenAIUpstreamCostSamples(samples, eligibleCount) {
		for _, sample := range samples {
			factors[sample.accountID] = sample.factor
		}
	}
	return factors
}

func applyOpenAIUpstreamCostFactors(candidates []openAIAccountCandidateScore, now time.Time, ratePolicy openAISchedulingRatePolicy) bool {
	samples := make([]openAIUpstreamCostSample, 0, len(candidates))
	eligibleCount := 0
	for i := range candidates {
		candidate := &candidates[i]
		candidate.upstreamCostFactor = openAIUpstreamCostNeutralFactor
		account := candidate.account
		if account == nil || (!account.IsOpenAIApiKey() && !account.IsOpenAIOAuth()) {
			continue
		}
		eligibleCount++
		if rate, ok := openAISchedulingRate(account, now, ratePolicy); ok {
			samples = append(samples, openAIUpstreamCostSample{target: i, rate: rate})
		}
	}
	if !normalizeOpenAIUpstreamCostSamples(samples, eligibleCount) {
		return false
	}
	for _, sample := range samples {
		candidates[sample.target].upstreamCostFactor = sample.factor
	}
	return true
}

func normalizeOpenAIUpstreamCostSamples(samples []openAIUpstreamCostSample, eligibleCount int) bool {
	if len(samples) < 2 || eligibleCount == 0 {
		return false
	}
	allEqual := true
	for i, sample := range samples {
		if i > 0 && sample.rate != samples[0].rate {
			allEqual = false
		}
	}
	if allEqual {
		return false
	}

	slices.SortFunc(samples, func(a, b openAIUpstreamCostSample) int {
		switch {
		case a.rate < b.rate:
			return -1
		case a.rate > b.rate:
			return 1
		default:
			return 0
		}
	})
	positiveStart := 0
	for positiveStart < len(samples) && samples[positiveStart].rate <= 0 {
		positiveStart++
	}
	positiveCount := len(samples) - positiveStart
	if positiveCount == 0 {
		return false
	}
	middle := positiveStart + positiveCount/2
	center := samples[middle].rate
	if positiveCount%2 == 0 {
		center = math.Exp((math.Log(samples[middle-1].rate) + math.Log(samples[middle].rate)) / 2)
	}
	if center <= 0 || math.IsNaN(center) || math.IsInf(center, 0) {
		return false
	}

	coverage := float64(len(samples)) / float64(eligibleCount)
	hasSignal := false
	for i := range samples {
		sample := &samples[i]
		rawFactor := 1.0
		if sample.rate > 0 {
			rawFactor = 1 / (1 + sample.rate/center)
		}
		sample.factor = clamp01(openAIUpstreamCostNeutralFactor + coverage*(rawFactor-openAIUpstreamCostNeutralFactor))
		hasSignal = hasSignal || sample.factor != openAIUpstreamCostNeutralFactor
	}
	return hasSignal
}

type openAILegacyUpstreamRateOrder struct {
	enabled bool
	rates   map[int64]float64
}

func newOpenAILegacyUpstreamRateOrder(accounts []*Account, now time.Time, ratePolicy openAISchedulingRatePolicy) openAILegacyUpstreamRateOrder {
	rates := make(map[int64]float64, len(accounts))
	var first float64
	distinct := false
	for _, account := range accounts {
		if account == nil {
			continue
		}
		if !account.IsOpenAIApiKey() && !account.IsOpenAIOAuth() {
			continue
		}
		rate, ok := openAISchedulingRate(account, now, ratePolicy)
		if !ok {
			continue
		}
		if len(rates) == 0 {
			first = rate
		} else if rate != first {
			distinct = true
		}
		rates[account.ID] = rate
	}
	return openAILegacyUpstreamRateOrder{enabled: len(rates) >= 2 && distinct, rates: rates}
}

// openAISchedulingRatePolicy 是调度成本信号的倍率来源；两个开关默认关闭，保持
// “OAuth 用参考倍率、API Key 只用有效新鲜探测倍率”的既有选择行为。
type openAISchedulingRatePolicy struct {
	oauthMultiplier     float64
	oauthUseAccountRate bool
	accountRateFallback bool
}

func defaultOpenAISchedulingRatePolicy() openAISchedulingRatePolicy {
	return openAISchedulingRatePolicy{oauthMultiplier: defaultOpenAIOAuthSchedulingRateMultiplier}
}

func openAISchedulingRate(account *Account, now time.Time, ratePolicy openAISchedulingRatePolicy) (float64, bool) {
	if account == nil {
		return 0, false
	}
	if account.IsOpenAIOAuth() {
		if ratePolicy.oauthUseAccountRate {
			return account.BillingRateMultiplier(), true
		}
		return ratePolicy.oauthMultiplier, true
	}
	if rate, ok := openAIFreshUpstreamBillingRate(account, now); ok {
		return rate, true
	}
	if ratePolicy.accountRateFallback && account.IsOpenAIApiKey() {
		return account.BillingRateMultiplier(), true
	}
	return 0, false
}

// compare returns -1 when a should be selected before b, 1 when b should be
// selected first, and 0 when the rate signal does not distinguish them.
func (o openAILegacyUpstreamRateOrder) compare(a, b *Account) int {
	if !o.enabled || a == nil || b == nil {
		return 0
	}
	aRate, aKnown := o.rates[a.ID]
	bRate, bKnown := o.rates[b.ID]
	if aKnown != bKnown {
		if aKnown {
			return -1
		}
		return 1
	}
	if !aKnown || aRate == bRate {
		return 0
	}
	if aRate < bRate {
		return -1
	}
	return 1
}

func openAIFreshUpstreamBillingRate(account *Account, now time.Time) (float64, bool) {
	if !isUpstreamBillingProbeAccount(account) {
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
	return upstreamBillingRateAt(snapshot.data, now)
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
	value, ok := extra[UpstreamBillingProbeExtraKey]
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

func openAIQuotaHeadroomFactor(account *Account, now time.Time) float64 {
	if account == nil || len(account.Extra) == 0 || openAIQuotaHeadroomSnapshotStale(account.Extra, now) {
		return openAIQuotaHeadroomNeutralFactor
	}
	window5h, window7d := openAICanonicalQuotaWindows(account.Extra, now)
	if !window7d.hasUsed || window7d.reset {
		return openAIQuotaHeadroomNeutralFactor
	}

	factor := 1 - clamp01(window7d.usedPercent/100)
	if window5h.hasUsed && !window5h.reset {
		remaining := 1 - clamp01(window5h.usedPercent/100)
		if remaining < openAIQuotaHeadroomSecondaryLowRemain {
			factor *= openAIQuotaHeadroomNeutralFactor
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
	if used, ok := resolveAccountExtraNumber(extra, "codex_5h_used_percent"); ok {
		window5h = openAICanonicalQuotaWindow{usedPercent: used, hasUsed: true, reset: openAIQuotaWindowReset(extra, "5h", now)}
	}
	if used, ok := resolveAccountExtraNumber(extra, "codex_7d_used_percent"); ok {
		window7d = openAICanonicalQuotaWindow{usedPercent: used, hasUsed: true, reset: openAIQuotaWindowReset(extra, "7d", now)}
	}
	if window5h.hasUsed && window7d.hasUsed {
		return window5h, window7d
	}

	snapshot := &OpenAICodexUsageSnapshot{}
	if used, ok := resolveAccountExtraNumber(extra, "codex_primary_used_percent"); ok {
		snapshot.PrimaryUsedPercent = &used
	}
	if used, ok := resolveAccountExtraNumber(extra, "codex_secondary_used_percent"); ok {
		snapshot.SecondaryUsedPercent = &used
	}
	if minutes := parseExtraInt(extra["codex_primary_window_minutes"]); minutes > 0 {
		snapshot.PrimaryWindowMinutes = &minutes
	}
	if minutes := parseExtraInt(extra["codex_secondary_window_minutes"]); minutes > 0 {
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
		return openAICanonicalQuotaWindow{usedPercent: *used, hasUsed: true, reset: openAIQuotaWindowReset(extra, window, now)}
	}
	if !window5h.hasUsed {
		window5h = fromRaw(normalized.Used5hPercent)
	}
	if !window7d.hasUsed {
		window7d = fromRaw(normalized.Used7dPercent)
	}
	return window5h, window7d
}

func openAISchedulingResetWindowEnd(account *Account, now time.Time) (time.Time, bool) {
	if account == nil {
		return time.Time{}, false
	}
	if end, ok := openAICodexWindowResetAt(account.Extra, "5h"); ok && now.Before(end) {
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
	updatedAt, err := parseTime(fmt.Sprint(updatedRaw))
	if err != nil {
		return true
	}
	return now.Sub(updatedAt) >= openAIQuotaHeadroomSnapshotStaleAfter
}

func clamp01(value float64) float64 {
	switch {
	case value < 0:
		return 0
	case value > 1:
		return 1
	default:
		return value
	}
}
