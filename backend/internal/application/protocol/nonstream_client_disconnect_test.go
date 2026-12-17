//go:build unit

package protocol

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNonStreamDisconnectDrainOptInAndDeadline(t *testing.T) {
	base, disabled := WithNonStreamDisconnectDrain(context.Background(), 0)
	require.Nil(t, disabled)
	require.Nil(t, NonStreamDisconnectDrainFromContext(base))

	parent, cancel := context.WithCancel(context.WithValue(context.Background(), struct{}{}, "request-value"))
	drainCtx, drain := WithNonStreamDisconnectDrain(parent, 30*time.Millisecond)
	upstreamCtx := DetachNonStreamUpstreamContext(drainCtx)
	require.Equal(t, "request-value", upstreamCtx.Value(struct{}{}))
	cancel()
	select {
	case <-upstreamCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("detached upstream context exceeded drain deadline")
	}
	disconnectedAt, ok := drain.DisconnectedAt()
	require.True(t, ok)
	require.False(t, disconnectedAt.IsZero())
	drain.Stop()
}

func TestNonStreamDisconnectDrainStopsWhenHandlerFinishes(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	drainCtx, drain := WithNonStreamDisconnectDrain(parent, time.Second)
	upstreamCtx := DetachNonStreamUpstreamContext(drainCtx)
	drain.Stop()
	select {
	case <-upstreamCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("handler cleanup did not cancel detached upstream work")
	}
}

func BenchmarkNonStreamDisconnectDrainTransport(b *testing.B) {
	parent, cancel := context.WithCancel(b.Context())
	defer cancel()
	b.ReportAllocs()
	for b.Loop() {
		ctx, drain := WithNonStreamDisconnectDrain(parent, 30*time.Minute)
		upstream := DetachNonStreamUpstreamContext(ctx)
		// Transports derive a child context for the actual exchange.
		_, stop := context.WithCancelCause(upstream)
		stop(nil)
		drain.Stop()
	}
}

func TestNonStreamDisconnectDrainTransportChild(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	ctx, drain := WithNonStreamDisconnectDrain(parent, time.Minute)
	defer drain.Stop()
	type key struct{}
	upstream := DetachNonStreamUpstreamContext(context.WithValue(ctx, key{}, "attempt"))
	child, stop := context.WithCancel(upstream)
	require.Equal(t, "attempt", child.Value(key{}))
	defer stop()
	cancel()
	require.NoError(t, child.Err())
	require.ErrorIs(t, DetachNonStreamUpstreamContext(ctx).Err(), context.Canceled, "admission stays canceled")
	drain.Stop()
	select {
	case <-child.Done():
		require.ErrorIs(t, context.Cause(child), context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("transport child outlived cleanup")
	}
}
