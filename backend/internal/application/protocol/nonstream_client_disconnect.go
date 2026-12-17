package protocol

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

type nonStreamDisconnectDrainKey struct{}

// NonStreamDisconnectDrain bounds accepted upstream work after client cancellation.
// The handler owns Stop and retains concurrency slots until forwarding returns.
type NonStreamDisconnectDrain struct {
	Timeout                time.Duration
	disconnectedAtUnixNano atomic.Int64
	mu                     sync.Mutex
	stopped                bool
	timer                  *time.Timer
	stop                   func() bool
	upstream               context.Context
	cancel                 context.CancelFunc
}

func WithNonStreamDisconnectDrain(ctx context.Context, timeout time.Duration) (context.Context, *NonStreamDisconnectDrain) {
	if ctx == nil || timeout <= 0 {
		return ctx, nil
	}
	d := &NonStreamDisconnectDrain{Timeout: timeout}
	d.upstream, d.cancel = context.WithCancel(context.Background())
	d.stop = context.AfterFunc(ctx, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.stopped {
			return
		}
		d.disconnectedAtUnixNano.CompareAndSwap(0, time.Now().UnixNano())
		d.timer = time.AfterFunc(d.Timeout, d.cancel)
	})
	return context.WithValue(ctx, nonStreamDisconnectDrainKey{}, d), d
}

func NonStreamDisconnectDrainFromContext(ctx context.Context) *NonStreamDisconnectDrain {
	if ctx == nil {
		return nil
	}
	d, _ := ctx.Value(nonStreamDisconnectDrainKey{}).(*NonStreamDisconnectDrain)
	return d
}

// Embed the request-wide cancellation lifecycle so transport children can
// register with it directly. Only the per-attempt context supplies user values.
type nonStreamUpstreamContext struct {
	context.Context
	values context.Context
}

func (c nonStreamUpstreamContext) Value(key any) any {
	if v := c.Context.Value(key); v != nil {
		return v
	}
	return c.values.Value(key)
}

// DetachNonStreamUpstreamContext keeps attempt values and the request-wide drain bound.
// Already-canceled admission and retries continue to observe their cancellation.
func DetachNonStreamUpstreamContext(ctx context.Context) context.Context {
	d := NonStreamDisconnectDrainFromContext(ctx)
	if d == nil || ctx.Err() != nil {
		return ctx
	}
	return nonStreamUpstreamContext{Context: d.upstream, values: context.WithoutCancel(ctx)}
}

func (d *NonStreamDisconnectDrain) DisconnectedAt() (time.Time, bool) {
	if d == nil {
		return time.Time{}, false
	}
	nanos := d.disconnectedAtUnixNano.Load()
	if nanos == 0 {
		return time.Time{}, false
	}
	return time.Unix(0, nanos), true
}

func (d *NonStreamDisconnectDrain) Stop() {
	if d == nil {
		return
	}
	d.stop()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stopped {
		return
	}
	d.stopped = true
	if d.timer != nil {
		d.timer.Stop()
	}
	d.cancel()
}
