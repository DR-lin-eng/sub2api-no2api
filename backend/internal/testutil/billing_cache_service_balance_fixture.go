package testutil

import (
	"context"
	"errors"
	"sync/atomic"
)

type BalanceEligibilityCacheStub struct {
	BillingCacheWorkerStub

	Balance                  float64 `json:"-" yaml:"-"`
	CacheMissAfterInvalidate bool    `json:"-" yaml:"-"`
	invalidated              atomic.Bool
	DeductCalls              atomic.Int64 `json:"-" yaml:"-"`
	InvalidateCalls          atomic.Int64 `json:"-" yaml:"-"`
}

func (s *BalanceEligibilityCacheStub) GetUserBalance(context.Context, int64) (float64, error) {
	if s.CacheMissAfterInvalidate && s.invalidated.Load() {
		return 0, errors.New("cache miss")
	}
	return s.Balance, nil
}

func (s *BalanceEligibilityCacheStub) DeductUserBalance(context.Context, int64, float64) error {
	s.DeductCalls.Add(1)
	return nil
}

func (s *BalanceEligibilityCacheStub) InvalidateUserBalance(context.Context, int64) error {
	s.InvalidateCalls.Add(1)
	s.invalidated.Store(true)
	return nil
}
