//go:build unit

package antigravity

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAntigravityOAuth_LoadProjectIDWithRetry_ContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc := &AntigravityOAuthService{}
	started := time.Now()
	_, err := svc.loadProjectIDWithRetry(ctx, "access-token", "", 3)
	elapsed := time.Since(started)

	require.Error(t, err)
	require.ErrorIs(t, err, context.Canceled)
	require.Less(t, elapsed, 2*time.Second, "a canceled project lookup must not sit through the 1s+2s+4s retry backoff")
}
