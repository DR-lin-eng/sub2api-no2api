package testutil

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type BalanceLoadUserRepoStub struct {
	MockUserRepo
	Calls   atomic.Int64  `json:"-" yaml:"-"`
	Delay   time.Duration `json:"-" yaml:"-"`
	Balance float64       `json:"-" yaml:"-"`
}

func (s *BalanceLoadUserRepoStub) GetByID(ctx context.Context, id int64) (*domain.User, error) {
	s.Calls.Add(1)
	if s.Delay > 0 {
		select {
		case <-time.After(s.Delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return &domain.User{ID: id, Balance: s.Balance}, nil
}

func (s *BalanceLoadUserRepoStub) ListUserAuthIdentities(context.Context, int64) ([]domain.UserAuthIdentityRecord, error) {
	return nil, nil
}

func (s *BalanceLoadUserRepoStub) UnbindUserAuthProvider(context.Context, int64, string) error {
	return nil
}
