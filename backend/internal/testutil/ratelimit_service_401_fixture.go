package testutil

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
)

type RateLimitAccountRepoStub struct {
	MockAccountRepoForGemini
	SetErrorCalls          int            `json:"-" yaml:"-"`
	TempCalls              int            `json:"-" yaml:"-"`
	RateLimitedCalls       int            `json:"-" yaml:"-"`
	ModelRateLimitCalls    int            `json:"-" yaml:"-"`
	UpdateCredentialsCalls int            `json:"-" yaml:"-"`
	UpdateExtraCalls       int            `json:"-" yaml:"-"`
	LastCredentials        map[string]any `json:"-" yaml:"-"`
	LastExtraUpdates       map[string]any `json:"-" yaml:"-"`
	LastErrorMsg           string         `json:"-" yaml:"-"`
	LastTempReason         string         `json:"-" yaml:"-"`
	LastModelRateScope     string         `json:"-" yaml:"-"`
	LastModelRateReason    string         `json:"-" yaml:"-"`
	LastErrorID            int64          `json:"-" yaml:"-"`
	LastTempID             int64          `json:"-" yaml:"-"`
	LastRateLimitedID      int64          `json:"-" yaml:"-"`
	LastRateLimitedResetAt time.Time      `json:"-" yaml:"-"`
	LastModelRateID        int64          `json:"-" yaml:"-"`
	LastModelRateResetAt   time.Time      `json:"-" yaml:"-"`
	tempErr                error
	DeleteIDs              []int64        `json:"-" yaml:"-"`
	DeleteCalls            int            `json:"-" yaml:"-"`
	DeleteApplied          bool           `json:"-" yaml:"-"`
	DeleteErr              error          `json:"-" yaml:"-"`
	DeleteExpected         map[string]any `json:"-" yaml:"-"`
}

func (r *RateLimitAccountRepoStub) SetError(ctx context.Context, id int64, errorMsg string) error {
	r.SetErrorCalls++
	r.LastErrorID = id
	r.LastErrorMsg = errorMsg
	return nil
}

func (r *RateLimitAccountRepoStub) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	r.TempCalls++
	r.LastTempID = id
	r.LastTempReason = reason
	return r.tempErr
}

func (r *RateLimitAccountRepoStub) SetRateLimited(ctx context.Context, id int64, resetAt time.Time) error {
	r.RateLimitedCalls++
	r.LastRateLimitedID = id
	r.LastRateLimitedResetAt = resetAt
	return nil
}

func (r *RateLimitAccountRepoStub) SetModelRateLimit(ctx context.Context, id int64, scope string, resetAt time.Time, reason ...string) error {
	r.ModelRateLimitCalls++
	r.LastModelRateID = id
	r.LastModelRateScope = scope
	r.LastModelRateResetAt = resetAt
	if len(reason) > 0 {
		r.LastModelRateReason = reason[0]
	}
	return nil
}

func (r *RateLimitAccountRepoStub) UpdateCredentials(ctx context.Context, id int64, credentials map[string]any) error {
	r.UpdateCredentialsCalls++
	r.LastCredentials = maputil.ShallowCopyMap(credentials)
	return nil
}

func (r *RateLimitAccountRepoStub) UpdateExtra(ctx context.Context, id int64, updates map[string]any) error {
	r.UpdateExtraCalls++
	r.LastExtraUpdates = maputil.ShallowCopyMap(updates)
	return nil
}

func (r *RateLimitAccountRepoStub) DeleteOAuthAccountIfCredentialsUnchanged(_ context.Context, _ int64, expected map[string]any) ([]int64, bool, error) {
	r.DeleteCalls++
	r.DeleteExpected = maputil.ShallowCopyMap(expected)
	return append([]int64(nil), r.DeleteIDs...), r.DeleteApplied, r.DeleteErr
}

type TokenCacheInvalidatorRecorder struct {
	Accounts []*domain.Account `json:"-" yaml:"-"`
	Err      error             `json:"-" yaml:"-"`
}

type Oauth401RuntimeCleanerRecorder struct {
	DeletedIDs []int64 `json:"-" yaml:"-"`
	clearedIDs []int64
}

func (*Oauth401RuntimeCleanerRecorder) BlockAccountScheduling(*domain.Account, time.Time, string) {}

func (r *Oauth401RuntimeCleanerRecorder) ClearAccountSchedulingBlock(accountID int64) {
	r.clearedIDs = append(r.clearedIDs, accountID)
}

func (r *Oauth401RuntimeCleanerRecorder) DeleteAccountRuntimeState(accountID int64) {
	r.DeletedIDs = append(r.DeletedIDs, accountID)
}

func (r *TokenCacheInvalidatorRecorder) InvalidateToken(ctx context.Context, account *domain.Account) error {
	r.Accounts = append(r.Accounts, account)
	return r.Err
}
