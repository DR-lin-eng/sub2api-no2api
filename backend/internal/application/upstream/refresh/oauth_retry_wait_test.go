//go:build unit

package refresh

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWaitOAuthRetry(t *testing.T) {
	t.Run("delay elapses", func(t *testing.T) {
		started := time.Now()
		require.NoError(t, WaitOAuthRetry(context.Background(), 30*time.Millisecond))
		require.GreaterOrEqual(t, time.Since(started), 25*time.Millisecond, "a normal retry wait must preserve the requested delay")
	})

	t.Run("zero delay", func(t *testing.T) {
		require.NoError(t, WaitOAuthRetry(context.Background(), 0))
	})

	t.Run("already canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		started := time.Now()
		require.ErrorIs(t, WaitOAuthRetry(ctx, 5*time.Second), context.Canceled)
		require.Less(t, time.Since(started), time.Second)
	})

	t.Run("canceled while waiting", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stop := time.AfterFunc(20*time.Millisecond, cancel)
		defer stop.Stop()
		started := time.Now()
		require.ErrorIs(t, WaitOAuthRetry(ctx, 5*time.Second), context.Canceled)
		require.Less(t, time.Since(started), time.Second)
	})

	t.Run("deadline while waiting", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		started := time.Now()
		require.ErrorIs(t, WaitOAuthRetry(ctx, 5*time.Second), context.DeadlineExceeded)
		require.Less(t, time.Since(started), time.Second)
	})
}
