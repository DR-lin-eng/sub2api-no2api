package handler

import (
	"context"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"golang.org/x/sync/semaphore"
)

type alphaSearchLimiter struct {
	limit int
	wait  time.Duration
	mu    sync.Mutex
	users map[int64]*alphaSearchSlots
}

type alphaSearchSlots struct {
	sem  *semaphore.Weighted
	refs int
}

func newAlphaSearchLimiter(cfg config.AlphaSearchConfig) *alphaSearchLimiter {
	if cfg.MaxConcurrentPerUser <= 0 {
		return nil
	}
	wait := time.Duration(cfg.WaitTimeoutSeconds) * time.Second
	if wait <= 0 {
		wait = 15 * time.Second
	}
	return &alphaSearchLimiter{
		limit: cfg.MaxConcurrentPerUser,
		wait:  wait,
		users: make(map[int64]*alphaSearchSlots),
	}
}

func (l *alphaSearchLimiter) acquire(ctx context.Context, userID int64) func() {
	l.mu.Lock()
	slots := l.users[userID]
	if slots == nil {
		slots = &alphaSearchSlots{sem: semaphore.NewWeighted(int64(l.limit))}
		l.users[userID] = slots
	}
	if slots.refs >= 3*l.limit {
		l.mu.Unlock()
		return nil
	}
	slots.refs++
	l.mu.Unlock()

	unref := func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		slots.refs--
		if slots.refs == 0 {
			delete(l.users, userID)
		}
	}

	waitCtx, cancel := context.WithTimeout(ctx, l.wait)
	defer cancel()
	if err := slots.sem.Acquire(waitCtx, 1); err != nil {
		unref()
		return nil
	}
	return sync.OnceFunc(func() {
		slots.sem.Release(1)
		unref()
	})
}
