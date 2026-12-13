package gateway

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestCodexProbeBudgetCapacityAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var budget codexProbeBudget
		const ceiling = 2
		require.NoError(t, budget.acquire(t.Context(), ceiling))
		require.NoError(t, budget.acquire(t.Context(), ceiling))
		ctx, cancel := context.WithCancel(t.Context())
		waiting := make(chan error, 1)
		go func() { waiting <- budget.acquire(ctx, ceiling) }()
		synctest.Wait()
		require.Empty(t, waiting)
		cancel()
		require.ErrorIs(t, <-waiting, context.Canceled)
		require.Equal(t, ceiling, budget.active)
		go func() { waiting <- budget.acquire(t.Context(), ceiling) }()
		synctest.Wait()
		require.Empty(t, waiting)
		budget.release(ceiling, nil)
		require.NoError(t, <-waiting)
		require.Equal(t, ceiling, budget.active)
		budget.release(ceiling, nil)
		budget.release(ceiling, nil)
		require.Zero(t, budget.active)
	})
}

func TestCodexProbeBudgetRateLimitAndGradualRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var b codexProbeBudget
		const ceiling = 8
		attempt := func(err error) {
			require.NoError(t, b.acquire(t.Context(), ceiling))
			b.release(ceiling, err)
		}
		rateLimit := codexProbeStatusError(http.StatusTooManyRequests, errors.New("fixture"))
		attempt(rateLimit)
		attempt(nil)
		attempt(rateLimit)
		require.Equal(t, ceiling, b.limit(ceiling))
		attempt(context.Canceled)
		attempt(rateLimit)
		require.ErrorIs(t, b.acquire(t.Context(), ceiling), errCodexProbeBackoff)
		require.True(t, b.coolingDown())
		require.Equal(t, 4, b.limit(ceiling))
		time.Sleep(openAICodexAutoProbeRetryInterval)
		attempt(nil)
		require.Equal(t, 4, b.limit(ceiling))
		for want := 5; want <= ceiling; want++ {
			time.Sleep(openAICodexAutoProbeRetryInterval)
			attempt(nil)
			attempt(nil)
			require.Equal(t, want, b.limit(ceiling))
		}
		for range 5 {
			attempt(rateLimit)
			attempt(rateLimit)
			time.Sleep(openAICodexAutoProbeRetryInterval)
		}
		require.Equal(t, 1, b.limit(ceiling))
		require.Zero(t, b.active)
	})
}

func TestCodexProbeEventRateLimit(t *testing.T) {
	cause := errors.New("fixture")
	for _, body := range []string{
		`{"status":429}`, `{"status_code":429}`, `{"error":{"status_code":429}}`,
		`{"response":{"error":{"status":429}}}`,
	} {
		err := codexProbeEventError([]byte(body), cause)
		require.ErrorIs(t, err, errCodexProbeRateLimited)
		require.ErrorIs(t, err, cause)
	}
	require.Same(t, cause, codexProbeEventError([]byte(`{"error":{"message":"429","status":503}}`), cause))
}

func TestCodexProbeBudgetSharedByGatewayInstances(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.CodexSimulation.ProbeConcurrency = 1
	account := automaticTurnStateTestAccount(21)
	const model = "gpt-5.6-codex"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered := make(chan struct{}, 4)
	dialer := &automaticTurnStateBlockingProbeDialer{entered: entered, release: make(chan struct{})}
	first := &OpenAIGatewayService{cfg: cfg, openaiWSPassthroughDialer: dialer}
	second := &OpenAIGatewayService{cfg: cfg, openaiWSPassthroughDialer: dialer}
	done := make(chan error, 2)
	go func() { _, err := first.runCodexProbeAttempt(ctx, account, model, false, nil); done <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("first attempt did not start")
	}
	// HTTP has no transport configured. A non-shared budget would immediately
	// return the dependency error instead of waiting for the WS reference.
	go func() { _, err := second.runCodexProbeAttempt(ctx, account, model, true, nil); done <- err }()
	require.Eventually(t, func() bool {
		processCodexProbeBudget.mu.Lock()
		defer processCodexProbeBudget.mu.Unlock()
		return processCodexProbeBudget.changed != nil && processCodexProbeBudget.active == 1
	}, time.Second, time.Millisecond)
	require.Empty(t, done)
	cancel()
	for range 2 {
		require.ErrorIs(t, <-done, context.Canceled)
	}
	processCodexProbeBudget.mu.Lock()
	defer processCodexProbeBudget.mu.Unlock()
	require.Zero(t, processCodexProbeBudget.active)
}
