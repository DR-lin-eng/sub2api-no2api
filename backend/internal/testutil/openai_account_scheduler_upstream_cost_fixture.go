package testutil

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func UpstreamCostTestAccount(id int64, status string, rate float64, receivedAt time.Time, interval time.Duration) *domain.Account {
	return &domain.Account{
		ID:       id,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Extra: map[string]any{
			domain.UpstreamBillingProbeExtraKey: map[string]any{
				"status": status,
				"data": map[string]any{
					"billing_scope":             "token",
					"resolved_rate_multiplier":  rate,
					"peak_rate_enabled":         false,
					"effective_rate_multiplier": rate,
				},
				"received_at":     receivedAt.UTC().Format(time.RFC3339Nano),
				"fresh_until":     receivedAt.Add(2 * interval).UTC().Format(time.RFC3339Nano),
				"last_attempt_at": receivedAt.UTC().Format(time.RFC3339Nano),
				"next_probe_at":   receivedAt.Add(interval).UTC().Format(time.RFC3339Nano),
			},
		},
	}
}

func UpstreamCostTestOAuthAccount(id int64) *domain.Account {
	return &domain.Account{ID: id, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
}
