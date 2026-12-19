package gateway

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// Only brand-new sessions need an in-flight reservation. Existing bindings
// retain their original deadline through retries, admission errors and vetoes.
const stickyReservationTTL = billing.StickySessionTTL / 2

type forwardStickyKey struct{}

// ForwardStickySession belongs to one serial forward loop. It observes the
// scheduler's effective group, including multi-group and Claude fallbacks.
type ForwardStickySession struct {
	svc                    *GatewayService
	hash                   string
	group, bound, reserved int64
	failed                 []int64
}

func (s *GatewayService) NewForwardStickySession(hash string) *ForwardStickySession {
	return &ForwardStickySession{svc: s, hash: hash}
}

func (f *ForwardStickySession) SelectionContext(ctx context.Context) context.Context {
	if f.hash == "" || f.svc.cache == nil {
		return ctx
	}
	return context.WithValue(ctx, forwardStickyKey{}, f)
}

func forwardSticky(ctx context.Context) *ForwardStickySession {
	f, _ := ctx.Value(forwardStickyKey{}).(*ForwardStickySession)
	return f
}

func (f *ForwardStickySession) observe(ctx context.Context, groupID *int64, id int64) {
	gid := protocol.DerefGroupID(groupID)
	if f.group != gid {
		f.Rollback(ctx)
		f.group = gid
		f.failed = nil
	}
	f.bound = id
}

// Admit runs after slot acquisition and profit revalidation. SET NX protects
// a concurrent owner even when a prefetch or cache read was unsuccessful.
func (f *ForwardStickySession) Admit(ctx context.Context, selection *scheduler.AccountSelectionResult) {
	if f.hash == "" || f.svc.cache == nil || f.bound != 0 || f.reserved != 0 || selection == nil || selection.Account == nil {
		return
	}
	cache, ok := f.svc.cache.(ports.StickySessionReservationCache)
	if !ok {
		return
	}
	id := selection.Account.ID
	if held, err := cache.ReserveSessionAccountID(ctx, f.group, f.hash, id, stickyReservationTTL); err != nil {
		slog.Warn("gateway.sticky_reservation_failed", "account_id", id, "error", err)
	} else if held {
		f.reserved = id
	}
}

// Failed records upstream attempts only. Load skips, profit vetoes and
// platform policy rejections cannot authorize replacing a healthy binding.
func (f *ForwardStickySession) Failed(ctx context.Context, a *domain.Account, model string) {
	if f.hash == "" || f.svc.cache == nil || a == nil {
		return
	}
	if !slices.Contains(f.failed, a.ID) {
		f.failed = append(f.failed, a.ID)
	}
	if protocol.ShouldClearStickySessionWithContext(ctx, a, model) {
		f.svc.clearGatewayStickyIfBound(ctx, &f.group, f.hash, a.ID)
	}
}

func (f *ForwardStickySession) Commit(ctx context.Context, accountID int64) {
	if f.hash == "" || f.svc.cache == nil {
		return
	}
	if f.reserved != 0 && !slices.Contains(f.failed, f.reserved) {
		f.failed = append(f.failed, f.reserved)
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := f.svc.BindStickySessionUnlessRebound(writeCtx, &f.group, f.hash, accountID, f.failed); err != nil {
		slog.Warn("gateway.sticky_commit_failed", "account_id", accountID, "error", err)
	}
	f.reserved = 0
}

func (f *ForwardStickySession) Rollback(ctx context.Context) {
	if f.reserved == 0 {
		return
	}
	cache, ok := f.svc.cache.(ports.StickySessionReservationCache)
	if !ok {
		return
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := cache.ReleaseReservedSessionAccountID(writeCtx, f.group, f.hash, f.reserved, stickyReservationTTL); err != nil {
		slog.Warn("gateway.sticky_rollback_failed", "account_id", f.reserved, "error", err)
	}
	f.reserved = 0
}

func (s *GatewayService) clearGatewayStickyIfBound(ctx context.Context, groupID *int64, hash string, accountID int64) {
	gid := protocol.DerefGroupID(groupID)
	if cache, ok := s.cache.(ports.StickySessionCompareAndDeleteCache); ok {
		_, _ = cache.DeleteSessionAccountIDIfBound(ctx, gid, hash, accountID)
	} else if forwardSticky(ctx) == nil {
		_ = s.cache.DeleteSessionAccountID(ctx, gid, hash)
	}
}
