package scheduler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// ollamaCloudUsage429SnapshotFreshness bounds how old the cached usage
// observation may be before a 429 stops trusting it. An exhausted window stays
// exhausted until its reset, so the bound only guards against snapshots from a
// previous window generation.
const ollamaCloudUsage429SnapshotFreshness = 30 * time.Minute

type rateLimitIfLaterSetter interface {
	SetRateLimitedIfLater(ctx context.Context, id int64, resetAt time.Time) error
}

func (s *RateLimitService) ollamaCloudUsage429CooldownEnabled() bool {
	return s != nil && s.cfg != nil && s.cfg.Gateway.OllamaCloudUsage429Cooldown
}

// handleOllamaCloudUsage429 cools a real Ollama Cloud usage account until the
// reset of its exhausted usage window instead of re-reading the 429 headers as
// an OpenAI/Anthropic limit. It only reads the usage snapshot the background
// refresher already stored on the account, so the 429 path performs no
// upstream probe and keeps no queue. It reports false when the snapshot cannot
// prove an exhausted window, leaving the existing 429 handling in charge.
func (s *RateLimitService) handleOllamaCloudUsage429(ctx context.Context, account *domain.Account, headers http.Header) bool {
	if !s.ollamaCloudUsage429CooldownEnabled() || s.accountRepo == nil || !gatewayprotocol.IsOllamaCloudUsageAccount(account) {
		return false
	}
	// The scheduler snapshot treats the usage observation as scheduler-neutral
	// and may lag behind, so read the authoritative row. This runs only on a
	// 429 from an eligible account.
	current, loadErr := s.accountRepo.GetByID(ctx, account.ID)
	if loadErr != nil || current == nil || !gatewayprotocol.IsOllamaCloudUsageAccount(current) {
		return false
	}
	now := time.Now()
	resetAt, ok := gatewayprotocol.OllamaCloudUsageExhaustionResetAt(
		gatewayprotocol.DecodeOllamaCloudUsageSnapshot(current.Extra), now, now.Add(-ollamaCloudUsage429SnapshotFreshness),
	)
	if !ok {
		return false
	}
	// An explicit Retry-After beyond the window reset is never shortened.
	if retry := parseRetryAfterResetTime(headers, now); retry != nil && retry.After(resetAt) {
		resetAt = *retry
	}
	var err error
	if extender, supported := s.accountRepo.(rateLimitIfLaterSetter); supported {
		err = extender.SetRateLimitedIfLater(ctx, account.ID, resetAt)
	} else {
		if current.RateLimitResetAt != nil && current.RateLimitResetAt.After(resetAt) {
			resetAt = *current.RateLimitResetAt
		}
		err = s.accountRepo.SetRateLimited(ctx, account.ID, resetAt)
	}
	if err != nil {
		slog.Warn("rate_limit_set_failed", "account_id", account.ID, "error", err)
		return false
	}
	s.notifyAccountSchedulingBlocked(account, resetAt, "ollama_429")
	slog.Info("ollama_cloud_usage_account_rate_limited", "account_id", account.ID, "reset_at", resetAt)
	return true
}
