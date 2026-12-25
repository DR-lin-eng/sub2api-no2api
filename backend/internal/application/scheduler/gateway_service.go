package scheduler

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type AccountWaitPlan struct {
	AccountID      int64
	MaxConcurrency int
	Timeout        time.Duration
	MaxWaiting     int
}

type AccountSelectionResult struct {
	EffectiveGroup            *domain.Group   `json:"-" yaml:"-"`
	SelectionCtx              context.Context `json:"-" yaml:"-"`
	Account                   *domain.Account
	Acquired                  bool
	ReleaseFunc               func()
	WaitPlan                  *AccountWaitPlan // nil means no wait allowed
	PriorityAdmissionTerminal bool             // low tier failed its only account probe
	profitGate                *ProfitControlGate
	// stickySessionHit marks a legacy-scheduler selection served by the session sticky binding.
	stickySessionHit      bool
	preserveStickyBinding bool
}

func (r *AccountSelectionResult) ProfitGateActive() bool {
	return r != nil && r.profitGate != nil
}

func (r *AccountSelectionResult) PreserveStickyBinding() bool {
	return r != nil && r.preserveStickyBinding
}

func (r *AccountSelectionResult) MarkPreserveStickyBinding() { r.preserveStickyBinding = true }

func PriorityAdmissionTerminalSelection(account *domain.Account, timeout time.Duration, maxWaiting int) *AccountSelectionResult {
	if account == nil {
		return nil
	}
	return &AccountSelectionResult{
		Account:                   account,
		PriorityAdmissionTerminal: true,
		WaitPlan: &AccountWaitPlan{
			AccountID:      account.ID,
			MaxConcurrency: account.Concurrency,
			Timeout:        timeout,
			MaxWaiting:     maxWaiting,
		},
	}
}

func (r *AccountSelectionResult) MarkStickySessionHit() { r.stickySessionHit = true }
