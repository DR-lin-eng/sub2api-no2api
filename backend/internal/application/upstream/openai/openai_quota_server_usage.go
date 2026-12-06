package openai

import (
	"sort"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

type serverUsageCycleWindow struct {
	limitID string
	minutes int64
	resets  int64
}

// enrichServerTokenUsageResetCycle derives the current cycle total from the
// server's daily buckets and the authoritative rate-limit reset window. The
// service does not expose per-request counts for this endpoint, so this is a
// token-only counter. Windows shorter than one day necessarily remain
// approximate because the server buckets are daily.
func enrichServerTokenUsageResetCycle(usage *gatewayprotocol.OpenAIServerTokenUsage, quota *gatewayprotocol.OpenAIQuotaUsage, now time.Time) {
	if usage == nil || quota == nil || len(usage.DailyUsageBuckets) == 0 {
		return
	}
	window, ok := selectServerUsageCycleWindow(quota)
	if !ok || window.minutes <= 0 || window.resets <= 0 {
		return
	}
	duration := time.Duration(window.minutes) * time.Minute
	resetAt := time.Unix(window.resets, 0).UTC()
	if !resetAt.After(now) {
		elapsed := now.Sub(resetAt)
		steps := elapsed/duration + 1
		resetAt = resetAt.Add(time.Duration(steps) * duration)
	}
	startAt := resetAt.Add(-duration)
	var total int64
	matched := false
	for _, bucket := range usage.DailyUsageBuckets {
		day, err := time.ParseInLocation("2006-01-02", bucket.StartDate, time.UTC)
		if err != nil || day.After(now) || !day.Add(24*time.Hour).After(startAt) || !day.Before(resetAt) {
			continue
		}
		total += bucket.Tokens
		matched = true
	}
	if !matched {
		return
	}
	usage.CurrentResetCycleTokens = &total
	usage.CurrentResetCycleWindowMinutes = window.minutes
	usage.CurrentResetCycleLimitID = window.limitID
	usage.CurrentResetCycleApproximate = window.minutes < 24*60 || startAt.Hour() != 0 || startAt.Minute() != 0
}

func selectServerUsageCycleWindow(quota *gatewayprotocol.OpenAIQuotaUsage) (serverUsageCycleWindow, bool) {
	if quota == nil {
		return serverUsageCycleWindow{}, false
	}
	candidates := make([]serverUsageCycleWindow, 0, 4)
	if bucket, ok := quota.RateLimitsByLimitID["codex"]; ok {
		candidates = append(candidates, serverUsageCycleWindowsForBucket("codex", bucket)...)
	}
	keys := make([]string, 0, len(quota.RateLimitsByLimitID))
	for key := range quota.RateLimitsByLimitID {
		if key != "codex" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		candidates = append(candidates, serverUsageCycleWindowsForBucket(key, quota.RateLimitsByLimitID[key])...)
	}
	if len(candidates) == 0 && quota.RateLimit != nil {
		for _, window := range []*gatewayprotocol.OpenAIRateLimitWindow{quota.RateLimit.PrimaryWindow, quota.RateLimit.SecondaryWindow} {
			if window != nil && window.LimitWindowSeconds > 0 && window.ResetAt > 0 {
				candidates = append(candidates, serverUsageCycleWindow{limitID: quota.RateLimit.LimitID, minutes: window.LimitWindowSeconds / 60, resets: window.ResetAt})
			}
		}
	}
	if len(candidates) == 0 {
		return serverUsageCycleWindow{}, false
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].minutes != candidates[j].minutes {
			return candidates[i].minutes > candidates[j].minutes
		}
		if candidates[i].limitID == "codex" && candidates[j].limitID != "codex" {
			return true
		}
		return candidates[i].limitID < candidates[j].limitID
	})
	return candidates[0], true
}

func serverUsageCycleWindowsForBucket(limitID string, bucket gatewayprotocol.OpenAIAppServerRateLimitBucket) []serverUsageCycleWindow {
	result := make([]serverUsageCycleWindow, 0, 2)
	for _, window := range []*gatewayprotocol.OpenAIAppServerRateLimitWindow{bucket.Primary, bucket.Secondary} {
		if window != nil && window.WindowDurationMins > 0 && window.ResetsAt > 0 {
			result = append(result, serverUsageCycleWindow{limitID: limitID, minutes: window.WindowDurationMins, resets: window.ResetsAt})
		}
	}
	if len(result) == 0 && bucket.WindowDurationMins > 0 && bucket.ResetsAt > 0 {
		result = append(result, serverUsageCycleWindow{limitID: limitID, minutes: bucket.WindowDurationMins, resets: bucket.ResetsAt})
	}
	return result
}
