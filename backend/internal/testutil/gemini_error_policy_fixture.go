package testutil

import (
	"context"
	"time"
)

type GeminiErrorPolicyRepo struct {
	MockAccountRepoForGemini
	setErrorCalls            int
	SetRateLimitedCalls      int    `json:"-" yaml:"-"`
	SetTempCalls             int    `json:"-" yaml:"-"`
	SetModelRateLimitedCalls int    `json:"-" yaml:"-"`
	LastModelScope           string `json:"-" yaml:"-"`
}

func (r *GeminiErrorPolicyRepo) SetError(_ context.Context, _ int64, _ string) error {
	r.setErrorCalls++
	return nil
}

func (r *GeminiErrorPolicyRepo) SetRateLimited(_ context.Context, _ int64, _ time.Time) error {
	r.SetRateLimitedCalls++
	return nil
}

func (r *GeminiErrorPolicyRepo) SetTempUnschedulable(_ context.Context, _ int64, _ time.Time, _ string) error {
	r.SetTempCalls++
	return nil
}

func (r *GeminiErrorPolicyRepo) SetModelRateLimit(_ context.Context, _ int64, scope string, _ time.Time, _ ...string) error {
	r.SetModelRateLimitedCalls++
	r.LastModelScope = scope
	return nil
}
