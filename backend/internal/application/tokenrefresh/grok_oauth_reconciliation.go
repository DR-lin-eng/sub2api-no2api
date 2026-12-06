package tokenrefresh

import (
	"context"
	"errors"
	"fmt"
	"time"

	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func (s *TokenRefreshService) ReconcileGrokOAuth(ctx context.Context, input grokupstream.GrokOAuthReconcileInput) (*grokupstream.GrokOAuthReconcileResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if input.Apply && input.DryRun {
		return nil, grokupstream.ErrGrokOAuthReconcileMode
	}
	if input.AfterID < 0 {
		return nil, grokupstream.ErrGrokOAuthReconcileCursor
	}
	limit := input.Limit
	maxPageSize := s.grokOAuthReconcileMaxPageSize()
	if limit == 0 {
		limit = min(grokupstream.DefaultGrokOAuthReconcilePageSize, maxPageSize)
	}
	if limit < 1 || limit > maxPageSize {
		return nil, grokupstream.ErrGrokOAuthReconcileLimit
	}
	refreshWindow := input.RefreshWindow
	if refreshWindow == 0 {
		refreshWindow = grokupstream.GrokTokenRefreshSkew
	}
	if refreshWindow < 0 || refreshWindow > grokupstream.MaxGrokOAuthReconcileWindow {
		return nil, grokupstream.ErrGrokOAuthReconcileWindow
	}
	if refreshWindow < grokupstream.GrokTokenRefreshSkew {
		refreshWindow = grokupstream.GrokTokenRefreshSkew
	}
	dryRun := !input.Apply

	pager := s.candidatePager
	if pager == nil {
		pager, _ = s.accountRepo.(OAuthRefreshCandidatePager)
	}
	if pager == nil {
		return nil, errors.New("OAuth refresh candidate pager is not configured")
	}
	page, err := pager.ListOAuthRefreshCandidatePage(ctx, OAuthRefreshPageOptions{
		Platforms:  []string{domain.PlatformGrok},
		AfterID:    input.AfterID,
		Limit:      limit,
		ActiveOnly: true,
		// Reconciliation scans OAuth only and intentionally does not require a
		// refresh token so structurally invalid rows remain discoverable.
		IncludeSetupToken:   false,
		RequireRefreshToken: false,
	})
	if err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("OAuth reconciliation repository returned a nil cursor page")
	}
	accounts := page.Accounts
	if !isStrictlyIncreasingAccountPage(accounts, input.AfterID) {
		return nil, errors.New("OAuth reconciliation repository returned an invalid cursor page")
	}

	result := &grokupstream.GrokOAuthReconcileResult{
		DryRun:  dryRun,
		Scanned: len(accounts),
		Items:   make([]grokupstream.GrokOAuthReconcileItem, 0, len(accounts)),
		HasMore: page.HasMore,
	}
	if result.HasMore {
		if page.NextAfterID <= input.AfterID {
			return nil, errors.New("OAuth reconciliation repository returned invalid cursor metadata")
		}
		result.NextAfterID = page.NextAfterID
	}

	registration, ok := s.grokRegistration()
	if !ok {
		return nil, errors.New("grok OAuth refresher is not registered")
	}
	conditionalErrorRepo, supportsConditionalError := s.accountRepo.(ports.GrokOAuthConditionalErrorRepository)
	if input.Apply && !supportsConditionalError {
		return nil, errors.New("grok OAuth conditional error mutation is not configured")
	}
	providerState := &TokenRefreshProviderState{
		service:      s,
		registration: registration,
		rateGate:     s.providerRateGate(domain.PlatformGrok),
		poolGate:     s.ProviderConcurrencyGate(domain.PlatformGrok),
	}

	for i := range accounts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		account := &accounts[i]
		reason, action, actionable := grokupstream.ClassifyGrokOAuthReconcileAccount(account, refreshWindow)
		if !actionable {
			result.Skipped++
			continue
		}
		result.Actionable++
		item := grokupstream.GrokOAuthReconcileItem{
			AccountID: account.ID,
			Reason:    reason,
			Action:    action,
			Outcome:   grokupstream.GrokOAuthReconcileOutcomePlanned,
		}
		if action == grokupstream.GrokOAuthReconcileActionBlock {
			result.WouldBlock++
		} else {
			result.WouldRefresh++
		}
		if dryRun {
			result.Items = append(result.Items, item)
			continue
		}

		switch action {
		case grokupstream.GrokOAuthReconcileActionBlock:
			latest, err := s.accountRepo.GetByID(ctx, account.ID)
			if err != nil || latest == nil {
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeFailed
				result.Failed++
				break
			}
			latestReason, latestAction, stillActionable := grokupstream.ClassifyGrokOAuthReconcileAccount(latest, refreshWindow)
			if !stillActionable || latestAction != grokupstream.GrokOAuthReconcileActionBlock {
				// The account changed after page hydration (for example, an admin
				// reauthorized it). Never apply a stale destructive action; the next
				// resumable scan can plan the fresh state.
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeSkipped
				result.Skipped++
				break
			}
			account = latest
			item.Reason = latestReason
			applied, err := conditionalErrorRepo.SetGrokOAuthErrorIfCredentialsUnchanged(
				ctx,
				account.ID,
				account.Credentials,
				"Grok OAuth credential reconciliation: missing refresh token",
			)
			if err != nil {
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeFailed
				result.Failed++
				break
			}
			if !applied {
				// Reauthorization won the compare-and-set race after the final
				// reread. The runtime fast path is installed only after the CAS
				// succeeds, so the fresh active account remains untouched.
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeSkipped
				result.Skipped++
				break
			}
			s.notifyAccountSchedulingBlocked(account, time.Time{}, "grok_oauth_reconcile_invalid")
			account.Status = domain.StatusError
			account.Schedulable = false
			cacheInvalidationFailed := s.cacheInvalidator == nil
			if s.cacheInvalidator != nil {
				if err := s.cacheInvalidator.InvalidateToken(ctx, account); err != nil {
					cacheInvalidationFailed = true
				}
			}
			result.Blocked++
			if cacheInvalidationFailed {
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomePartial
				result.Partial++
			} else {
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeApplied
			}
		case grokupstream.GrokOAuthReconcileActionRefresh:
			if providerState.isTripped() {
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeSkipped
				result.Skipped++
				break
			}
			if providerState.isTripped() {
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeSkipped
				result.Skipped++
				break
			}
			refreshErr := s.RefreshWithRetryWithRateGate(ctx, account, registration.Refresher, registration.Executor, refreshWindow, providerState)
			providerState.recordResult(refreshErr)
			var permanentErr *accountPermanentRefreshError
			switch {
			case refreshErr == nil:
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeApplied
				result.Refreshed++
			case errors.Is(refreshErr, ErrRefreshSkipped):
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeSkipped
				result.Skipped++
			case errors.As(refreshErr, &permanentErr) && permanentErr.persistentlyBlocked:
				item.Reason = grokupstream.GrokOAuthReconcileReasonCredentialRejected
				item.Action = grokupstream.GrokOAuthReconcileActionBlock
				result.Blocked++
				if permanentErr.cacheInvalidationFailed {
					item.Outcome = grokupstream.GrokOAuthReconcileOutcomePartial
					result.Partial++
				} else {
					item.Outcome = grokupstream.GrokOAuthReconcileOutcomeApplied
				}
			default:
				item.Outcome = grokupstream.GrokOAuthReconcileOutcomeFailed
				result.Failed++
			}
		default:
			return nil, fmt.Errorf("unsupported Grok OAuth reconciliation action")
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

func (s *TokenRefreshService) grokOAuthReconcileMaxPageSize() int {
	return grokupstream.MaxGrokOAuthReconcilePageSize
}

func (s *TokenRefreshService) grokRegistration() (TokenRefreshRegistration, bool) {
	for _, registration := range s.registrations {
		if registration.Platform == domain.PlatformGrok && registration.Refresher != nil {
			return registration, true
		}
	}
	return TokenRefreshRegistration{}, false
}
