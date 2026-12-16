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
