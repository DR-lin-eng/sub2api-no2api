package openaiws

import (
	"context"
	"errors"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/stretchr/testify/require"
)

func TestOpenAIWSDownstreamWriteContext_CancellationOwnership(t *testing.T) {
	t.Run("ordinary control cancellation propagates without lifecycle hook", func(t *testing.T) {
		controlCtx, cancelControl := context.WithCancelCause(context.Background())
		cancelControl(context.Canceled)

		writeCtx, cancelWrite := NewOpenAIWSDownstreamWriteContext(controlCtx, nil, time.Second)
		defer cancelWrite()
		require.ErrorIs(t, writeCtx.Err(), context.Canceled)
	})

	t.Run("lease loss keeps current write alive until client lifecycle ends", func(t *testing.T) {
		lifecycleCtx, cancelLifecycle := context.WithCancelCause(context.Background())
		controlCtx, cancelControl := context.WithCancelCause(lifecycleCtx)
		hooks := &OpenAIWSIngressHooks{ClientLifecycleContext: lifecycleCtx}
		writeCtx, cancelWrite := NewOpenAIWSDownstreamWriteContext(controlCtx, hooks, time.Second)
		defer cancelWrite()

		cancelControl(appscheduler.ErrOpenAIWSIngressLeaseLost)
		select {
		case <-writeCtx.Done():
			t.Fatalf("lease loss unexpectedly canceled downstream write: %v", writeCtx.Err())
		case <-time.After(20 * time.Millisecond):
		}

		clientDisconnected := errors.New("client disconnected")
		cancelLifecycle(clientDisconnected)
		<-writeCtx.Done()
		require.ErrorIs(t, context.Cause(writeCtx), clientDisconnected)
	})
}
