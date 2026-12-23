//go:build integration

package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestConcurrentRateLimitFallbackNeverShortensReset(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	account := mustCreateAccount(t, client, &domain.Account{Name: "concurrent-cooldown", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth})
	t.Cleanup(func() {
		// This committed fixture also publishes scheduler events. Keep the
		// shared integration database clean for later repository suites.
		_, eventErr := integrationDB.ExecContext(ctx, "DELETE FROM scheduler_outbox WHERE account_id = $1", account.ID)
		accountErr := client.Account.DeleteOneID(account.ID).Exec(ctx)
		require.NoError(t, eventErr)
		require.NoError(t, accountErr)
	})
	repo := newAccountRepositoryWithSQL(client, integrationDB, nil)
	reset := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	const model = "gpt-5.4"
	require.NoError(t, repo.SetRateLimitedIfLater(ctx, account.ID, reset))
	require.NoError(t, repo.SetModelRateLimit(ctx, account.ID, model, reset, "observed-reset"))
	var wg sync.WaitGroup
	errors := make(chan error, 24)
	for i := range 12 {
		wg.Go(func() {
			earlier := time.Now().UTC().Add(time.Duration(i+1) * time.Second)
			errors <- repo.SetRateLimitedIfLater(ctx, account.ID, earlier)
			errors <- repo.SetModelRateLimitIfLater(ctx, account.ID, model, earlier, "fallback")
		})
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		require.NoError(t, err)
	}
	got, err := repo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	require.WithinDuration(t, reset, *got.RateLimitResetAt, time.Second)
	limits := got.Extra["model_rate_limits"].(map[string]any)
	entry := limits[model].(map[string]any)
	require.Equal(t, reset.Format(time.RFC3339), entry["rate_limit_reset_at"])
	require.Equal(t, "observed-reset", entry["reason"])
	// A later fallback extends, and an explicit reset/recovery may still shorten.
	later := reset.Add(time.Hour)
	require.NoError(t, repo.SetModelRateLimitIfLater(ctx, account.ID, model, later, "later"))
	require.NoError(t, repo.SetModelRateLimit(ctx, account.ID, model, reset, "explicit"))
	got, err = repo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	entry = got.Extra["model_rate_limits"].(map[string]any)[model].(map[string]any)
	require.Equal(t, reset.Format(time.RFC3339), entry["rate_limit_reset_at"])
	require.Equal(t, "explicit", entry["reason"])
}
