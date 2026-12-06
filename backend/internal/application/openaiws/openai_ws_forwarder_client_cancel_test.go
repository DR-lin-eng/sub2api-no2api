package openaiws

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenAIWSDetachedReadContextBoundsDrainFromCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	readCtx, canceledAt, release := OpenAIWSDetachedReadContext(ctx, 80*time.Millisecond)
	defer release()

	cancel()
	require.NoError(t, readCtx.Err(), "client cancellation must not end an in-flight upstream read")
	require.Eventually(t, func() bool { return !canceledAt().IsZero() }, time.Second, time.Millisecond)
	select {
	case <-readCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("drain budget did not end the detached read context")
	}
	require.GreaterOrEqual(t, time.Since(canceledAt()), 80*time.Millisecond)
}
