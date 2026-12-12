package scheduler

import (
	"context"
	"log/slog"
	"math"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

const (
	profitControlRateEpsilon             = 1e-9
	ProfitControlFilterReasonThreshold   = "profit_threshold"
	profitControlFilterReasonInvalidRate = "profit_invalid_account_rate"
)

type ProfitControlGateCtxKey struct{}

type profitControlSuppressCtxKey struct{}

type ProfitControlGate struct {
	groupID   int64
	platform  string
	threshold float64
	pricingAt time.Time
}

// WithGatewayTokenRequestPricing freezes token pricing for the request. Media-only
// and metadata endpoints deliberately do not call this function.
func WithGatewayTokenRequestPricing(ctx context.Context) (context.Context, time.Time) {
	if ctx == nil {
		ctx = context.Background()
	}
	pricingAt := timezone.Now()
	ctx = context.WithValue(ctx, domain.TokenRequestPricingAtCtxKey{}, pricingAt)
	if group, ok := ctx.Value(ctxkey.Group).(*domain.Group); ok && domain.IsGroupContextValid(group) {
		ctx = context.WithValue(ctx, domain.TokenRequestBillingGroupCtxKey{}, group)
	}
	return ctx, pricingAt
}

func GatewayTokenRequestPricingAtFromContext(ctx context.Context) time.Time {
	pricingAt, _ := domain.TokenRequestPricingAtFromContext(ctx)
	return pricingAt
}

func TokenRequestBillingGroupFromContext(ctx context.Context) *domain.Group {
	if ctx == nil {
		return nil
	}
	if ctx.Value(domain.ApiKeyGroupRoutingAttemptKey{}) != nil {
		if group, _ := ctx.Value(domain.TokenRequestBillingGroupCtxKey{}).(*domain.Group); domain.IsGroupContextValid(group) {
			return group
		}
	}
	if group := domain.CurrentAPIKeyRoutingGroup(ctx); domain.IsGroupContextValid(group) {
		return group
	}
	group, _ := ctx.Value(domain.TokenRequestBillingGroupCtxKey{}).(*domain.Group)
	if domain.IsGroupContextValid(group) {
		return group
	}
	return nil
}

// WithOpenAIProfitControlSuppressed keeps media, count-token, and live traffic
// outside token profit admission even if a defensive scheduler entry is used.
func WithOpenAIProfitControlSuppressed(ctx context.Context) context.Context {
	return context.WithValue(ctx, profitControlSuppressCtxKey{}, struct{}{})
}

func profitControlSuppressed(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	_, ok := ctx.Value(profitControlSuppressCtxKey{}).(struct{})
	return ok
}

func ClampProfitControlThreshold(threshold float64) float64 {
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 {
		return 0
	}
	return threshold
}

func ProfitControlOverThreshold(upstream, threshold float64) bool {
	return upstream-threshold > profitControlRateEpsilon*math.Max(1, math.Abs(threshold))
}

func ResolveProfitControlGate(
	ctx context.Context,
	groupID *int64,
	loadGroup func(context.Context, int64) (*domain.Group, error),
	resolveUserRate func(context.Context, int64, int64, float64) float64,
) *ProfitControlGate {
	if ctx == nil || groupID == nil || *groupID <= 0 || profitControlSuppressed(ctx) {
		return nil
	}
	pricingAt, ok := domain.TokenRequestPricingAtFromContext(ctx)
	if !ok {
		return nil
	}

	var group *domain.Group
	if current, ok := ctx.Value(ctxkey.Group).(*domain.Group); ok && domain.IsGroupContextValid(current) && current.ID == *groupID {
		group = current
	} else if loadGroup != nil {
		loaded, err := loadGroup(ctx, *groupID)
		if err != nil {
			slog.Warn("profit_control_group_load_failed", "group_id", *groupID, "error", err)
			return nil
		}
		group = loaded
	}
	if group == nil || !group.ProfitControlEnabled || !ProfitControlPlatformSupported(group.Platform) {
		return nil
	}

	billingGroup := TokenRequestBillingGroupFromContext(ctx)
	if billingGroup == nil {
		if current, ok := ctx.Value(ctxkey.Group).(*domain.Group); ok && domain.IsGroupContextValid(current) {
			billingGroup = current
		} else {
			billingGroup = group
		}
	}
	downstream := billingGroup.RateMultiplier
	if userID, _ := ctx.Value(ctxkey.UserID).(int64); userID > 0 {
		if rate, known := domain.RequestBillingRate(ctx, userID, billingGroup.ID); known {
			downstream = rate
		} else if resolveUserRate != nil {
			downstream = resolveUserRate(ctx, userID, billingGroup.ID, billingGroup.RateMultiplier)
		}
	}
	downstream *= billingGroup.PeakMultiplierAt(pricingAt)
	threshold := ClampProfitControlThreshold(
		downstream * (1 - group.ProfitMinMargin - group.ProfitSafetyBuffer),
	)
	return &ProfitControlGate{
		groupID:   group.ID,
		platform:  group.Platform,
		threshold: threshold,
		pricingAt: pricingAt,
	}
}

func InstallProfitControlGate(ctx context.Context, groupID *int64, gate *ProfitControlGate) context.Context {
	existing, _ := ctx.Value(ProfitControlGateCtxKey{}).(*ProfitControlGate)
	if gate == nil {
		if existing != nil && groupID != nil && existing.groupID != *groupID {
			return context.WithValue(ctx, ProfitControlGateCtxKey{}, (*ProfitControlGate)(nil))
		}
		return ctx
	}
	if existing != nil && existing.groupID == gate.groupID {
		return ctx
	}
	return context.WithValue(ctx, ProfitControlGateCtxKey{}, gate)
}

func OpenAIPricingAtFromContext(ctx context.Context) time.Time {
	return GatewayTokenRequestPricingAtFromContext(ctx)
}

func ProfitControlVetoReason(ctx context.Context, account *domain.Account) (bool, string) {
	gate, _ := ctx.Value(ProfitControlGateCtxKey{}).(*ProfitControlGate)
	if gate == nil || account == nil {
		return false, ""
	}
	if account.RateMultiplier == nil || math.IsNaN(*account.RateMultiplier) ||
		math.IsInf(*account.RateMultiplier, 0) || *account.RateMultiplier < 0 {
		return true, profitControlFilterReasonInvalidRate
	}
	if ProfitControlOverThreshold(*account.RateMultiplier, gate.threshold) {
		return true, ProfitControlFilterReasonThreshold
	}
	return false, ""
}

func OpenAIProfitControlVeto(ctx context.Context, account *domain.Account) (bool, string) {
	return ProfitControlVetoReason(ctx, account)
}

func ProfitControlVetoLatest(ctx context.Context, selected *domain.Account, snapshot OpenAIAccountSnapshotReader) (*domain.Account, bool, string) {
	snapshot = nilcontract.Normalize(snapshot)
	gate, _ := ctx.Value(ProfitControlGateCtxKey{}).(*ProfitControlGate)
	if gate == nil || selected == nil {
		return selected, false, ""
	}
	latest := selected
	if snapshot != nil {
		refreshed, err := snapshot.GetAccount(ctx, selected.ID)
		if err != nil {
			slog.Warn("profit_control_account_refresh_failed", "account_id", selected.ID, "error", err)
		} else if refreshed != nil && !refreshed.UpdatedAt.Before(selected.UpdatedAt) {
			latest = refreshed
		}
	}
	vetoed, reason := ProfitControlVetoReason(ctx, latest)
	return latest, vetoed, reason
}

func AttachSelectionProfitGate(ctx context.Context, selection *AccountSelectionResult) *AccountSelectionResult {
	if selection == nil {
		return nil
	}
	if gate, _ := ctx.Value(ProfitControlGateCtxKey{}).(*ProfitControlGate); gate != nil {
		selection.profitGate = gate
	}
	return selection
}

func ContextWithSelectionProfitGate(ctx context.Context, selection *AccountSelectionResult) context.Context {
	if selection == nil || selection.profitGate == nil {
		return ctx
	}
	return context.WithValue(ctx, ProfitControlGateCtxKey{}, selection.profitGate)
}

func GatewayProfitControlGateActive(ctx context.Context) bool {
	gate, _ := ctx.Value(ProfitControlGateCtxKey{}).(*ProfitControlGate)
	return gate != nil
}

func ResetProfitControlGateForTurn(ctx context.Context, groupID *int64) (context.Context, *int64) {
	if existing, _ := ctx.Value(ProfitControlGateCtxKey{}).(*ProfitControlGate); existing != nil {
		id := existing.groupID
		groupID = &id
		ctx = context.WithValue(ctx, ProfitControlGateCtxKey{}, (*ProfitControlGate)(nil))
	}
	return ctx, groupID
}
