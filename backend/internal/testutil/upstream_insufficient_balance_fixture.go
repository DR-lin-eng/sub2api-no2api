package testutil

import (
	"context"
)

type InsufficientBalanceAccountRepoStub struct {
	RateLimitAccountRepoStub
	SetSchedulableCalls int   `json:"-" yaml:"-"`
	LastSchedulableID   int64 `json:"-" yaml:"-"`
	LastSchedulable     bool  `json:"-" yaml:"-"`
	SetSchedulableErr   error `json:"-" yaml:"-"`
}

func (r *InsufficientBalanceAccountRepoStub) SetSchedulable(_ context.Context, id int64, schedulable bool) error {
	r.SetSchedulableCalls++
	r.LastSchedulableID = id
	r.LastSchedulable = schedulable
	return r.SetSchedulableErr
}
