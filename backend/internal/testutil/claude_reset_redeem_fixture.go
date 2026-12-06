package testutil

import (
	"context"
	"errors"
	"sync"
	"time"
)

type RedeemLeaseStub struct {
	mu   sync.Mutex
	keys map[string]bool
	Fail bool `json:"-" yaml:"-"`
}

func (s *RedeemLeaseStub) TryAcquireLeaderLock(_ context.Context, key, _ string, _ time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Fail {
		return false, errors.New("unavailable")
	}
	if s.keys == nil {
		s.keys = map[string]bool{}
	}
	if s.keys[key] {
		return false, nil
	}
	s.keys[key] = true
	return true, nil
}

func (s *RedeemLeaseStub) ReleaseLeaderLock(_ context.Context, key, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.keys, key)
	return nil
}
