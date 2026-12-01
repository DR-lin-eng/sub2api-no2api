//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

func TestProbeSnapshotWritesGroupTextOnlyWhenGroupSyncEnabled(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	repo := newAccountRepositoryWithSQL(tx.Client(), tx, nil)
	notes := "old notes"
	for _, groupSync := range []bool{true, false} {
		account := mustCreateAccount(t, tx.Client(), &service.Account{
			Name:        "probe-group-sync",
			Notes:       &notes,
			Platform:    service.PlatformOpenAI,
			Type:        service.AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-group"},
			Extra: map[string]any{
				service.UpstreamBillingProbeEnabledExtraKey:     true,
				service.UpstreamBillingGroupSyncEnabledExtraKey: groupSync,
			},
		})
		_, err := tx.ExecContext(ctx, "UPDATE accounts SET notes = $1 WHERE id = $2", notes, account.ID)
		require.NoError(t, err)
		loaded, err := repo.GetByID(ctx, account.ID)
		require.NoError(t, err)
		require.NoError(t, repo.UpdateUpstreamBillingProbeSnapshot(ctx, loaded, &service.UpstreamBillingProbeSnapshot{
			Status:        service.UpstreamBillingProbeStatusOK,
			LastAttemptAt: time.Now().UTC(),
			GroupSync:     &service.BillingGroupInfo{Name: "Upstream Team", Description: "synced"},
		}, nil))
		got, err := repo.GetByID(ctx, account.ID)
		require.NoError(t, err)
		require.NotContains(t, got.Extra[service.UpstreamBillingProbeExtraKey], "group_sync")
		if groupSync {
			require.Equal(t, "Upstream Team", got.Name)
			require.NotNil(t, got.Notes)
			require.Equal(t, "synced", *got.Notes)
		} else {
			require.Equal(t, "probe-group-sync", got.Name)
			require.NotNil(t, got.Notes)
			require.Equal(t, notes, *got.Notes)
		}
	}
}

func TestDisablingProbeClearsGroupSync(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	repo := newAccountRepositoryWithSQL(tx.Client(), tx, nil)
	account := mustCreateAccount(t, tx.Client(), &service.Account{
		Name:        "probe-group-sync-off",
		Platform:    service.PlatformOpenAI,
		Type:        service.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-group-off"},
		Extra: map[string]any{
			service.UpstreamBillingProbeEnabledExtraKey:     true,
			service.UpstreamBillingGroupSyncEnabledExtraKey: true,
		},
	})
	loaded, err := repo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	disabled := false
	require.NoError(t, repo.UpdateWithAccountBillingSettings(ctx, loaded, service.AccountBillingSettingsUpdate{ProbeEnabled: &disabled}))
	got, err := repo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	require.Equal(t, false, got.Extra[service.UpstreamBillingGroupSyncEnabledExtraKey])
}
