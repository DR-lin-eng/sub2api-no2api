package domain

import (
	"encoding/json"
	"fmt"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

type grokBillingEligibilitySnapshot struct {
	status, weeklyStatus, monthlyStatus int
	plan                                string
	usageObserved                       bool
	usedObserved                        bool
	monthlyLimitCents                   float64
	monthlyLimitObserved                bool
	monthlyUpdatedAt                    string
	partial                             bool
	failedWindows                       int
}

func grokBillingEligibilitySnapshotFromExtra(extra map[string]any) (grokBillingEligibilitySnapshot, bool) {
	if extra == nil {
		return grokBillingEligibilitySnapshot{}, false
	}
	raw, ok := extra[GrokBillingExtraKey]
	if !ok || raw == nil {
		return grokBillingEligibilitySnapshot{}, false
	}
	switch billing := raw.(type) {
	case *xai.BillingSummary:
		if billing == nil {
			return grokBillingEligibilitySnapshot{}, false
		}
		return grokBillingEligibilitySnapshot{
			status: billing.StatusCode, weeklyStatus: billing.WeeklyStatusCode, monthlyStatus: billing.MonthlyStatusCode,
			plan: billing.Plan, usageObserved: billing.UsagePercent != nil, usedObserved: billing.UsedPercent != nil,
			monthlyLimitCents: derefFloat64(billing.MonthlyLimitCents), monthlyLimitObserved: billing.MonthlyLimitCents != nil,
			monthlyUpdatedAt: billing.MonthlyUpdatedAt, partial: billing.Partial, failedWindows: len(billing.FailedWindows),
		}, true
	case xai.BillingSummary:
		return grokBillingEligibilitySnapshot{
			status: billing.StatusCode, weeklyStatus: billing.WeeklyStatusCode, monthlyStatus: billing.MonthlyStatusCode,
			plan: billing.Plan, usageObserved: billing.UsagePercent != nil, usedObserved: billing.UsedPercent != nil,
			monthlyLimitCents: derefFloat64(billing.MonthlyLimitCents), monthlyLimitObserved: billing.MonthlyLimitCents != nil,
			monthlyUpdatedAt: billing.MonthlyUpdatedAt, partial: billing.Partial, failedWindows: len(billing.FailedWindows),
		}, true
	case map[string]any:
		status, statusOK := cachedBillingStatusCode(billing, "status_code")
		weekly, weeklyOK := cachedBillingStatusCode(billing, "weekly_status_code")
		monthly, monthlyOK := cachedBillingStatusCode(billing, "monthly_status_code")
		if !statusOK || !weeklyOK || !monthlyOK {
			return grokBillingEligibilitySnapshot{}, false
		}
		_, usageOK := cachedBillingFloatValue(billing, "usage_percent")
		_, usedOK := cachedBillingFloatValue(billing, "used_percent")
		monthlyLimit, monthlyLimitOK := cachedBillingFloatValue(billing, "monthly_limit_cents")
		partial, _ := billing["partial"].(bool)
		monthlyUpdatedAt, _ := billing["monthly_updated_at"].(string)
		failedWindows := 0
		if values, ok := billing["failed_windows"].([]any); ok {
			failedWindows = len(values)
		}
		plan, _ := billing["plan"].(string)
		return grokBillingEligibilitySnapshot{
			status: status, weeklyStatus: weekly, monthlyStatus: monthly, plan: plan,
			usageObserved: usageOK, usedObserved: usedOK, monthlyLimitCents: monthlyLimit,
			monthlyLimitObserved: monthlyLimitOK, monthlyUpdatedAt: monthlyUpdatedAt,
			partial: partial, failedWindows: failedWindows,
		}, true
	default:
		return grokBillingEligibilitySnapshot{}, false
	}
}

func derefFloat64(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

func cachedBillingFloatValue(values map[string]any, key string) (float64, bool) {
	value, ok := values[key]
	if !ok || value == nil {
		return 0, false
	}
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

const GrokQuotaSnapshotExtraKey = "grok_usage_snapshot"

func GrokBillingSnapshotFromExtra(extra map[string]any) (*xai.BillingSummary, error) {
	if extra == nil {
		return nil, nil
	}
	raw, ok := extra[GrokBillingExtraKey]
	if !ok || raw == nil {
		return nil, nil
	}
	switch snapshot := raw.(type) {
	case *xai.BillingSummary:
		return snapshot, nil
	case xai.BillingSummary:
		return &snapshot, nil
	case map[string]any:
		data, err := json.Marshal(snapshot)
		if err != nil {
			return nil, err
		}
		var out xai.BillingSummary
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
		return &out, nil
	default:
		data, err := json.Marshal(raw)
		if err != nil {
			return nil, fmt.Errorf("marshal grok billing snapshot: %w", err)
		}
		var out xai.BillingSummary
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
		return &out, nil
	}
}

func cachedBillingStatusCode(snapshot map[string]any, key string) (int, bool) {
	value, exists := snapshot[key]
	if !exists || value == nil {
		return 0, true
	}
	switch typed := value.(type) {
	case int:
		return typed, true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), int64(int(typed)) == typed
	case float64:
		converted := int(typed)
		return converted, float64(converted) == typed
	case json.Number:
		converted, err := typed.Int64()
		return int(converted), err == nil && int64(int(converted)) == converted
	default:
		return 0, false
	}
}

func GrokQuotaSnapshotFromExtra(extra map[string]any) (*xai.QuotaSnapshot, error) {
	if extra == nil {
		return nil, nil
	}
	raw, ok := extra[GrokQuotaSnapshotExtraKey]
	if !ok || raw == nil {
		return nil, nil
	}
	switch snapshot := raw.(type) {
	case *xai.QuotaSnapshot:
		return snapshot, nil
	case xai.QuotaSnapshot:
		return &snapshot, nil
	case map[string]any:
		data, err := json.Marshal(snapshot)
		if err != nil {
			return nil, err
		}
		var out xai.QuotaSnapshot
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
		return &out, nil
	default:
		data, err := json.Marshal(raw)
		if err != nil {
			return nil, fmt.Errorf("marshal grok quota snapshot: %w", err)
		}
		var out xai.QuotaSnapshot
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
		return &out, nil
	}
}
