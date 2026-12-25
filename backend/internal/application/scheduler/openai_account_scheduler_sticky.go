package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *DefaultOpenAIAccountScheduler) SelectBySessionHash(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
) (*AccountSelectionResult, int64, error) {
	sessionHash := strings.TrimSpace(req.SessionHash)
	if sessionHash == "" || s == nil || s.service == nil {
		return nil, 0, nil
	}

	accountID := req.StickyAccountID
	if accountID <= 0 {
		if !s.cachePresent {
			return nil, 0, nil
		}
		var err error
		accountID, err = s.sticky.GetStickySessionAccountID(ctx, req.GroupID, sessionHash)
		if err != nil || accountID <= 0 {
			return nil, 0, nil
		}
	}
	if accountID <= 0 {
		return nil, 0, nil
	}
	if req.ExcludedIDs != nil {
		if _, excluded := req.ExcludedIDs[accountID]; excluded {
			return nil, 0, nil
		}
	}

	ctx = WithOpenAIImageSizeStickyAccount(ctx, accountID)

	account, err := s.service.GetSchedulableAccount(ctx, accountID)
	if err != nil {
		return nil, 0, nil
	}
	if account == nil {
		if req.EphemeralStickyAccount {
			s.sticky.DropOpenAIContentSessionCandidate(ctx, req.GroupID, sessionHash, accountID)
		} else {
			_ = s.sticky.DeleteStickySessionAccountID(ctx, req.GroupID, sessionHash)
		}
		return nil, 0, nil
	}
	// A policy exclusion must not destroy the other platform's session binding.
	if domain.CompositePoolActive(ctx) && domain.CompositePoolPlatformDenied(ctx, account.Platform) {
		return nil, 0, nil
	}
	if gatewayprotocol.ShouldClearStickySessionWithContext(ctx, account, req.RequestedModel) || !domain.CompositeSchedulingPlatformMatchesAccount(ctx, account, NormalizeOpenAICompatiblePlatform(req.Platform)) || !account.IsOpenAICompatible() || !account.IsSchedulableWithContext(ctx) {
		if req.EphemeralStickyAccount {
			s.sticky.DropOpenAIContentSessionCandidate(ctx, req.GroupID, sessionHash, accountID)
		} else {
			_ = s.sticky.DeleteStickySessionAccountID(ctx, req.GroupID, sessionHash)
		}
		return nil, 0, nil
	}
	if s.shouldPreserveUnsupportedSticky(ctx, account, req) {
		return nil, accountID, nil
	}
	if !s.IsAccountRequestCompatible(ctx, account, req) ||
		!AccountSupportsOpenAICapabilities(account, req.RequiredCapability, req.RequiredImageCapability) {
		return nil, 0, nil
	}
	if !s.IsAccountTransportCompatible(account, req.RequiredTransport) {
		if !req.EphemeralStickyAccount {
			_ = s.sticky.DeleteStickySessionAccountID(ctx, req.GroupID, sessionHash)
		}
		return nil, 0, nil
	}
	original := account
	account = s.service.RecheckSelectedOpenAIAccountFromDB(ctx, account, req.GroupID, req.Platform, req.RequestedModel, req.RequireCompact, req.RequiredCapability)
	if account == nil && req.RequestedModel != "" {
		latest := s.service.RecheckSelectedOpenAIAccountFromDB(ctx, original, req.GroupID, req.Platform, "", req.RequireCompact, req.RequiredCapability)
		if s.shouldPreserveUnsupportedSticky(ctx, latest, req) {
			return nil, accountID, nil
		}
	}
	if account == nil || !s.service.OpenAIAccountMatchesSchedulingGroup(account, req.GroupID) {
		if req.EphemeralStickyAccount {
			s.sticky.DropOpenAIContentSessionCandidate(ctx, req.GroupID, sessionHash, accountID)
		} else {
			_ = s.sticky.DeleteStickySessionAccountID(ctx, req.GroupID, sessionHash)
		}
		return nil, 0, nil
	}
	if !s.IsAccountTransportCompatible(account, req.RequiredTransport) ||
		!AccountSupportsOpenAICapabilities(account, req.RequiredCapability, req.RequiredImageCapability) {
		if !req.EphemeralStickyAccount {
			_ = s.sticky.DeleteStickySessionAccountID(ctx, req.GroupID, sessionHash)
		}
		return nil, 0, nil
	}
	if req.IsStreaming {
		if _, degraded := s.streamRecovery.OpenAIStreamCandidateTier(account.ID, time.Now()); degraded {
			return nil, 0, nil
		}
	}
	escapeCfg := s.policy.OpenAIStickyEscapeConfig()
	contentSessionOverflow := OpenAIContentSessionRequestOverflow(ctx)
	if reason, errorRate, ttft, shouldEscape := s.shouldEscapeStickyAccount(accountID, escapeCfg); !contentSessionOverflow && shouldEscape && !req.DisableStickyEscape {
		slog.Info("sticky_escape_triggered",
			"account_id", accountID,
			"reason", reason,
			"error_rate", errorRate,
			"ttft", ttft,
		)
		return nil, accountID, nil
	}
	result, acquireErr := s.slots.TryAcquireAccountSlot(ctx, accountID, account.Concurrency)
	if errors.Is(acquireErr, ErrPriorityAdmissionUnavailable) {
		return nil, 0, acquireErr
	}
	if acquireErr != nil && req.DisableStickyEscape {
		return nil, 0, acquireErr
	}
	if acquireErr == nil && result != nil && result.Acquired {
		if !req.EphemeralStickyAccount {
			_ = s.sticky.RefreshStickySessionTTL(ctx, req.GroupID, sessionHash, s.policy.OpenAIWSSessionStickyTTL())
		}
		return &AccountSelectionResult{
			Account:     account,
			Acquired:    true,
			ReleaseFunc: result.ReleaseFunc,
		}, 0, nil
	}

	cfg := s.policy.SchedulingConfig()
	// Keep a healthy sticky conversation on its account while the bounded wait
	// queue still has room. Escaping on the first full-slot observation made
	// short bursts migrate to a cache-cold account even though the original
	// account could have admitted the request shortly afterwards. Only spill
	// over once the queue is saturated (or when no queue is configured).
	// WaitPlan.MaxConcurrency 使用 Concurrency（非 EffectiveLoadFactor），因为 WaitPlan 控制的是 Redis 实际并发槽位等待。
	if s.concurrencyService != nil {
		if escapeCfg.Enabled && !req.DisableStickyEscape && !contentSessionOverflow && acquireErr == nil && result != nil && !result.Acquired {
			waitingCount, waitErr := s.concurrencyService.GetAccountWaitingCount(ctx, accountID)
			queueSaturated := cfg.StickySessionMaxWaiting <= 0 || (waitErr == nil && waitingCount >= cfg.StickySessionMaxWaiting)
			if queueSaturated {
				errorRate, ttft := 0.0, 0.0
				if s.stats != nil {
					errorRate, ttft, _ = s.stats.Snapshot(accountID)
				}
				slog.Info("sticky_escape_triggered",
					"account_id", accountID,
					"reason", "concurrency_full_queue_saturated",
					"waiting_count", waitingCount,
					"max_waiting", cfg.StickySessionMaxWaiting,
					"error_rate", errorRate,
					"ttft", ttft,
				)
				return nil, accountID, nil
			}
		}
		return &AccountSelectionResult{
			Account: account,
			WaitPlan: &AccountWaitPlan{
				AccountID:      accountID,
				MaxConcurrency: account.Concurrency,
				Timeout:        cfg.StickySessionWaitTimeout,
				MaxWaiting:     cfg.StickySessionMaxWaiting,
			},
		}, 0, nil
	}
	return nil, 0, nil
}

func (s *DefaultOpenAIAccountScheduler) shouldPreserveUnsupportedSticky(ctx context.Context, account *domain.Account, req domain.OpenAIAccountScheduleRequest) bool {
	if account == nil || req.RequestedModel == "" || domain.CompositePoolActive(ctx) || !account.IsSchedulableWithContext(ctx) ||
		!domain.CompositeSchedulingPlatformMatchesAccount(ctx, account, NormalizeOpenAICompatiblePlatform(req.Platform)) ||
		!s.service.OpenAIAccountMatchesSchedulingGroup(account, req.GroupID) ||
		!AccountSupportsOpenAICapabilities(account, req.RequiredCapability, req.RequiredImageCapability) ||
		!s.IsAccountTransportCompatible(account, req.RequiredTransport) {
		return false
	}
	if compatible, reason := s.IsAccountRequestCompatibleReason(ctx, account, req); compatible || reason != "model_not_supported" {
		return false
	}
	account = s.service.RecheckSelectedOpenAIAccountFromDB(ctx, account, req.GroupID, req.Platform, "", req.RequireCompact, req.RequiredCapability)
	if account == nil || SupportsOpenAIRequestModel(ctx, account, req.RequestedModel, req.RequireCompact) {
		return false
	}
	check := req
	check.RequestedModel = ""
	check.RequireCompact = false
	return s.IsAccountRequestCompatible(ctx, account, check)
}

// selectByContentSessionBurstCandidates keeps overflow scheduling on a bounded
// per-session candidate set. A busy candidate yields a normal WaitPlan rather
// than falling through to another full account-pool scan.
func (s *DefaultOpenAIAccountScheduler) selectByContentSessionBurstCandidates(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
) (*AccountSelectionResult, error) {
	candidates, count := s.sticky.NextOpenAIContentSessionBurstCandidates(ctx, req.GroupID, req.SessionHash)
	var waitSelection *AccountSelectionResult
	for i := 0; i < count; i++ {
		candidateReq := req
		candidateReq.StickyAccountID = candidates[i]
		candidateReq.StickyWeighted = false
		candidateReq.EphemeralStickyAccount = true
		selection, _, err := s.SelectBySessionHash(ctx, candidateReq)
		if err != nil {
			return nil, err
		}
		if selection == nil || selection.Account == nil {
			continue
		}
		if selection.Acquired {
			return selection, nil
		}
		if selection.PriorityAdmissionTerminal {
			return selection, nil
		}
		if waitSelection == nil {
			waitSelection = selection
		}
	}
	return waitSelection, nil
}

func openAIAccountCandidatePoolOAuthOnly(candidates []*domain.Account) bool {
	if len(candidates) == 0 {
		return false
	}
	for _, candidate := range candidates {
		if candidate == nil || !candidate.IsOpenAIOAuth() {
			return false
		}
	}
	return true
}

func (s *DefaultOpenAIAccountScheduler) shouldEscapeStickyAccount(accountID int64, cfg domain.OpenAIStickyEscapeConfig) (reason string, errorRate float64, ttft float64, shouldEscape bool) {
	if !cfg.Enabled || s == nil || s.stats == nil || accountID <= 0 {
		return "", 0, 0, false
	}
	errorRate, ttft, hasTTFT := s.stats.Snapshot(accountID)
	if hasTTFT && ttft > cfg.TtftMs {
		return "ttft", errorRate, ttft, true
	}
	if errorRate > cfg.ErrorRate {
		return "error_rate", errorRate, ttft, true
	}
	return "", errorRate, ttft, false
}
