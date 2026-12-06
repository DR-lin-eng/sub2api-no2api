//go:build unit || benchmark || schedulerfixture

package service

import (
	"context"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
)

// reproVideoBillingRepo 是 UsageBillingRepository 的内存实现。
// holds 按 holdKey 保存冻结记录，bind 行为与真实 PostgreSQL 实现保持一致：
// 命中 0 行时返回 ErrBalanceHoldNotFound，而不是静默成功。
type reproVideoBillingRepo struct {
	holds          map[string]*BalanceHoldRecord
	reserveCalls   []*BalanceHoldCommand
	captureCalls   []*BalanceHoldCommand
	releaseCalls   []*BalanceHoldCommand
	bindCalls      int
	statusCalls    []string
	bindErr        error
	lookupErr      error
	captureErr     error
	captureApplied *bool
	releaseErr     error
	statusErr      error
}

func newReproVideoBillingRepo() *reproVideoBillingRepo {
	return &reproVideoBillingRepo{holds: map[string]*BalanceHoldRecord{}}
}

func (r *reproVideoBillingRepo) Apply(context.Context, *UsageBillingCommand) (*UsageBillingApplyResult, error) {
	return &UsageBillingApplyResult{Applied: true}, nil
}

func (r *reproVideoBillingRepo) ReserveBatchImageBalance(context.Context, *BatchImageBalanceHoldCommand) (*BatchImageBalanceHoldResult, error) {
	return &BatchImageBalanceHoldResult{Applied: true}, nil
}

func (r *reproVideoBillingRepo) CaptureBatchImageBalance(context.Context, *BatchImageBalanceHoldCommand) (*BatchImageBalanceHoldResult, error) {
	return &BatchImageBalanceHoldResult{Applied: true}, nil
}

func (r *reproVideoBillingRepo) ReleaseBatchImageBalance(context.Context, *BatchImageBalanceHoldCommand) (*BatchImageBalanceHoldResult, error) {
	return &BatchImageBalanceHoldResult{Applied: true}, nil
}

func (r *reproVideoBillingRepo) ReserveBalance(_ context.Context, cmd *BalanceHoldCommand) (*BalanceHoldResult, error) {
	r.reserveCalls = append(r.reserveCalls, cmd)
	return &BalanceHoldResult{Applied: true}, nil
}

func (r *reproVideoBillingRepo) CaptureBalance(_ context.Context, cmd *BalanceHoldCommand) (*BalanceHoldResult, error) {
	r.captureCalls = append(r.captureCalls, cmd)
	if r.captureErr != nil {
		return nil, r.captureErr
	}
	if r.captureApplied != nil && !*r.captureApplied {
		// 真实仓储按 request id 幂等：同一指纹重复提交时返回 Applied=false。
		return &BalanceHoldResult{Applied: false}, nil
	}
	return &BalanceHoldResult{Applied: true}, nil
}

func (r *reproVideoBillingRepo) ReleaseBalance(_ context.Context, cmd *BalanceHoldCommand) (*BalanceHoldResult, error) {
	r.releaseCalls = append(r.releaseCalls, cmd)
	if r.releaseErr != nil {
		return nil, r.releaseErr
	}
	return &BalanceHoldResult{Applied: true}, nil
}

func (r *reproVideoBillingRepo) CreateBalanceHold(_ context.Context, record *BalanceHoldRecord) error {
	if record == nil {
		return nil
	}
	copied := *record
	r.holds[copied.HoldKey] = &copied
	return nil
}

func (r *reproVideoBillingRepo) BindBalanceHoldUpstreamRequest(_ context.Context, holdKey, upstreamRequestID string, accountID int64) error {
	r.bindCalls++
	if r.bindErr != nil {
		return r.bindErr
	}
	record := r.holds[holdKey]
	if record == nil {
		// 真实 SQL 是 UPDATE ... WHERE hold_key = $1，命中 0 行必须报错，
		// 否则调用方会把「库里没有这条冻结」误认为绑定成功。
		return appbilling.ErrBalanceHoldNotFound
	}
	record.UpstreamRequestID = upstreamRequestID
	if accountID > 0 {
		record.AccountID = accountID
	}
	return nil
}

func (r *reproVideoBillingRepo) GetBalanceHoldByUpstreamRequestID(_ context.Context, upstreamRequestID string) (*BalanceHoldRecord, error) {
	if r.lookupErr != nil {
		return nil, r.lookupErr
	}
	for _, record := range r.holds {
		if record.UpstreamRequestID == upstreamRequestID {
			return record, nil
		}
	}
	return nil, nil
}

func (r *reproVideoBillingRepo) UpdateBalanceHoldStatus(_ context.Context, holdKey, status string, actualAmount *float64) error {
	r.statusCalls = append(r.statusCalls, status)
	if r.statusErr != nil {
		return r.statusErr
	}
	record := r.holds[holdKey]
	if record == nil {
		return nil
	}
	if record.Status != BalanceHoldStatusPending {
		return nil
	}
	record.Status = status
	if actualAmount != nil {
		value := *actualAmount
		record.ActualAmount = &value
	}
	return nil
}

func (r *reproVideoBillingRepo) ListExpiredBalanceHolds(_ context.Context, now time.Time, limit int) ([]*BalanceHoldRecord, error) {
	out := make([]*BalanceHoldRecord, 0, len(r.holds))
	for _, record := range r.holds {
		if record.Status != BalanceHoldStatusPending {
			continue
		}
		if record.ExpiresAt.After(now) {
			continue
		}
		out = append(out, record)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (r *reproVideoBillingRepo) ReserveVideoBalance(ctx context.Context, record *BalanceHoldRecord) (*BalanceHoldRecord, error) {
	if err := r.CreateBalanceHold(ctx, record); err != nil {
		return nil, err
	}
	return r.holds[record.HoldKey], nil
}

func (r *reproVideoBillingRepo) CaptureVideoBalance(ctx context.Context, input *VideoBalanceCapture) (*VideoBalanceCaptureResult, error) {
	record := r.holds[input.HoldKey]
	if record == nil {
		return nil, appbilling.ErrBalanceHoldNotFound
	}
	if record.Status != BalanceHoldStatusPending {
		return &VideoBalanceCaptureResult{Record: record}, nil
	}
	cmd := &BalanceHoldCommand{RequestID: appbilling.BalanceCaptureRequestID(record.HoldKey), APIKeyID: record.APIKeyID,
		UserID: record.UserID, HoldKey: record.HoldKey, HoldAmount: record.HoldAmount, ActualAmount: input.UsageLog.ActualCost}
	applied, err := r.CaptureBalance(ctx, cmd)
	if err != nil {
		return nil, err
	}
	if err := r.UpdateBalanceHoldStatus(ctx, record.HoldKey, BalanceHoldStatusSettled, &cmd.ActualAmount); err != nil {
		return nil, err
	}
	return &VideoBalanceCaptureResult{Record: record, Billing: &UsageBillingApplyResult{Applied: applied.Applied}}, nil
}

func (r *reproVideoBillingRepo) ReleaseVideoBalance(ctx context.Context, record *BalanceHoldRecord) (*BalanceHoldRecord, error) {
	current := r.holds[record.HoldKey]
	if current == nil {
		return nil, appbilling.ErrBalanceHoldNotFound
	}
	if current.Status != BalanceHoldStatusPending {
		return current, nil
	}
	_, err := r.ReleaseBalance(ctx, &BalanceHoldCommand{RequestID: appbilling.BalanceReleaseRequestID(record.HoldKey),
		APIKeyID: record.APIKeyID, UserID: record.UserID, HoldKey: record.HoldKey, HoldAmount: record.HoldAmount})
	if err != nil {
		return nil, err
	}
	if err := r.UpdateBalanceHoldStatus(ctx, record.HoldKey, BalanceHoldStatusReleased, nil); err != nil {
		return nil, err
	}
	return current, nil
}

// reproGatewayCache 是可注入失败的 GatewayCache 假实现。
type reproGatewayCache struct {
	setErr error
	getErr error
	values map[string]int64
}

func (c *reproGatewayCache) GetSessionAccountID(_ context.Context, _ int64, key string) (int64, error) {
	if c.getErr != nil {
		return 0, c.getErr
	}
	return c.values[key], nil
}

func (c *reproGatewayCache) SetSessionAccountID(_ context.Context, _ int64, key string, accountID int64, _ time.Duration) error {
	if c.setErr != nil {
		return c.setErr
	}
	if c.values == nil {
		c.values = map[string]int64{}
	}
	c.values[key] = accountID
	return nil
}

func (c *reproGatewayCache) RefreshSessionTTL(context.Context, int64, string, time.Duration) error {
	return nil
}

func (c *reproGatewayCache) DeleteSessionAccountID(context.Context, int64, string) error { return nil }

func reproExpiredHold(repo *reproVideoBillingRepo, holdKey string, amount float64) *BalanceHoldRecord {
	now := time.Now()
	record := &BalanceHoldRecord{
		HoldKey:           holdKey,
		UpstreamRequestID: "upstream-" + holdKey,
		UserID:            42,
		APIKeyID:          7,
		GroupID:           3,
		AccountID:         99,
		Model:             "grok-video-repro",
		Resolution:        VideoBillingResolution720P,
		DurationSeconds:   8,
		HoldAmount:        amount,
		Currency:          gatewaycore.VideoBalanceHoldCurrency,
		Status:            BalanceHoldStatusPending,
		ExpiresAt:         now.Add(-time.Minute),
		CreatedAt:         now.Add(-time.Hour),
		UpdatedAt:         now.Add(-time.Hour),
	}
	repo.holds[record.HoldKey] = record
	return record
}
