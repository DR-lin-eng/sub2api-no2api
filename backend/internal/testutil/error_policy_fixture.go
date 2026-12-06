package testutil

import (
	"context"
	"time"
)

type ErrorPolicyRepoStub struct {
	MockAccountRepoForGemini
	TempCalls           int                          `json:"-" yaml:"-"`
	SetErrCalls         int                          `json:"-" yaml:"-"`
	LastErrorMsg        string                       `json:"-" yaml:"-"`
	ModelRateLimitCalls []modelNotFoundRateLimitCall `json:"-" yaml:"-"`
}

func (r *ErrorPolicyRepoStub) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	r.TempCalls++
	return nil
}

func (r *ErrorPolicyRepoStub) SetError(ctx context.Context, id int64, errorMsg string) error {
	r.SetErrCalls++
	r.LastErrorMsg = errorMsg
	return nil
}

func (r *ErrorPolicyRepoStub) SetModelRateLimit(_ context.Context, id int64, scope string, resetAt time.Time, reason ...string) error {
	call := modelNotFoundRateLimitCall{AccountID: id, Scope: scope, ResetAt: resetAt}
	if len(reason) > 0 {
		call.Reason = reason[0]
	}
	r.ModelRateLimitCalls = append(r.ModelRateLimitCalls, call)
	return nil
}
