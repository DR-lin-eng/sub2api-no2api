//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestAnthropicUsageRecoveryCannotClearNewerRateLimit(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	account := mustCreateAccount(t, client, &domain.Account{Name: "anthropic-observed-recovery", Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth})
	t.Cleanup(func() {
		_, eventErr := integrationDB.ExecContext(ctx, "DELETE FROM scheduler_outbox WHERE account_id = $1", account.ID)
		accountErr := client.Account.DeleteOneID(account.ID).Exec(ctx)
		require.NoError(t, eventErr)
		require.NoError(t, accountErr)
	})
	repo := newAccountRepositoryWithSQL(client, integrationDB, nil)
	limitedAt := time.Now().UTC().Truncate(time.Microsecond)
	resetAt := limitedAt.Add(time.Hour)
	require.NoError(t, client.Account.UpdateOneID(account.ID).SetRateLimitedAt(limitedAt).SetRateLimitResetAt(resetAt).Exec(ctx))
	newReset := resetAt.Add(time.Hour)
	require.NoError(t, client.Account.UpdateOneID(account.ID).SetRateLimitResetAt(newReset).Exec(ctx))
	cleared, err := repo.ClearAnthropicOAuthRateLimitIfObserved(ctx, account.ID, limitedAt, resetAt)
	require.NoError(t, err)
	require.False(t, cleared)
	latest, err := repo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	require.WithinDuration(t, newReset, *latest.RateLimitResetAt, time.Microsecond)
	cleared, err = repo.ClearAnthropicOAuthRateLimitIfObserved(ctx, account.ID, limitedAt, newReset)
	require.NoError(t, err)
	require.True(t, cleared)
	latest, err = repo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	require.Nil(t, latest.RateLimitedAt)
	require.Nil(t, latest.RateLimitResetAt)
}
