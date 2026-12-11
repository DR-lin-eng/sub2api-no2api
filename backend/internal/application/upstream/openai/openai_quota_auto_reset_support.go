package openai

import (
	"context"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
)

type openAIAutoResetCreditCandidate struct{ ID, ExpiresAt string }
type openAIAutoResetUsage struct {
	FetchedAt             int64
	RateLimit             *gatewayprotocol.OpenAIRateLimit
	RateLimitResetCredits *gatewayprotocol.OpenAIRateLimitResetCredits
	snapshot              *gatewayprotocol.OpenAIQuotaUsage
	autoResetCandidates   []openAIAutoResetCreditCandidate
}
type autoResetCandidateCollectorKey struct{}
type autoResetCandidateCollector struct {
	candidates []openAIAutoResetCreditCandidate
}

func captureAutoResetCandidates(ctx context.Context, details *openAIRateLimitResetCreditDetails) {
	if collector, _ := ctx.Value(autoResetCandidateCollectorKey{}).(*autoResetCandidateCollector); collector != nil && details != nil {
		collector.candidates = details.AutoResetCandidates
	}
}
func (s *OpenAIQuotaService) QueryAutoResetUsage(ctx context.Context, accountID int64) (*openAIAutoResetUsage, error) {
	collector := &autoResetCandidateCollector{}
	usage, err := s.QueryUsage(context.WithValue(ctx, autoResetCandidateCollectorKey{}, collector), accountID)
	if err != nil || usage == nil {
		return nil, err
	}
	return &openAIAutoResetUsage{FetchedAt: usage.FetchedAt, RateLimit: usage.RateLimit, RateLimitResetCredits: usage.RateLimitResetCredits, snapshot: usage, autoResetCandidates: collector.candidates}, nil
}

type openAIAutoResetPostResult struct {
	AccountStateRecovered bool
	WarningCode           string
	Quota                 *openAIAutoResetUsage
}

func (s *OpenAIQuotaAutoResetService) postReset(ctx context.Context, accountID int64) openAIAutoResetPostResult {
	result := openAIAutoResetPostResult{}
	if s.recoverer == nil {
		result.WarningCode = "reset_credit_account_recovery_failed"
		return result
	}
	if _, err := s.recoverer.RecoverAccountState(ctx, accountID, scheduler.AccountRecoveryOptions{InvalidateToken: true}); err != nil {
		result.WarningCode = "reset_credit_account_recovery_failed"
		return result
	}
	result.AccountStateRecovered = true
	usage, err := s.quota.QueryAutoResetUsage(ctx, accountID)
	if err != nil || usage == nil {
		result.WarningCode = "reset_credit_cache_refresh_failed"
		return result
	}
	if err := s.persistFreshUsage(ctx, accountID, usage, time.Now()); err != nil {
		result.WarningCode = "reset_credit_cache_refresh_failed"
		return result
	}
	if err := s.quota.CacheRateLimitSnapshot(ctx, accountID, usage.publicUsage()); err != nil {
		result.WarningCode = "reset_credit_cache_refresh_failed"
		return result
	}
	result.Quota = usage
	return result
}

func (u *openAIAutoResetUsage) publicUsage() *gatewayprotocol.OpenAIQuotaUsage {
	if u == nil {
		return nil
	}
	if u.snapshot != nil {
		return u.snapshot
	}
	return &gatewayprotocol.OpenAIQuotaUsage{FetchedAt: u.FetchedAt, RateLimit: u.RateLimit, RateLimitResetCredits: u.RateLimitResetCredits}
}
