package openaiws

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// openAIWSDetachedReadContext keeps the request deadline but drops client
// cancellation for upstream WS reads. Once ctx is canceled, the returned
// context ends after drainBudget, and the cancellation time is reported.
func OpenAIWSDetachedReadContext(ctx context.Context, drainBudget time.Duration) (context.Context, func() time.Time, func()) {
	if ctx == nil {
		return context.Background(), func() time.Time { return time.Time{} }, func() {}
	}
	detached := context.WithoutCancel(ctx)
	var readCtx context.Context
	var cancelRead context.CancelFunc
	if deadline, ok := ctx.Deadline(); ok {
		readCtx, cancelRead = context.WithDeadline(detached, deadline)
	} else {
		readCtx, cancelRead = context.WithCancel(detached)
	}
	var canceledAtNano atomic.Int64
	var timerMu sync.Mutex
	var drainTimer *time.Timer
	stopAfter := context.AfterFunc(ctx, func() {
		canceledAtNano.Store(time.Now().UnixNano())
		if drainBudget <= 0 {
			return
		}
		timerMu.Lock()
		drainTimer = time.AfterFunc(drainBudget, cancelRead)
		timerMu.Unlock()
	})
	canceledAt := func() time.Time {
		if n := canceledAtNano.Load(); n != 0 {
			return time.Unix(0, n)
		}
		return time.Time{}
	}
	release := func() {
		stopAfter()
		timerMu.Lock()
		if drainTimer != nil {
			drainTimer.Stop()
		}
		timerMu.Unlock()
		cancelRead()
	}
	return readCtx, canceledAt, release
}
