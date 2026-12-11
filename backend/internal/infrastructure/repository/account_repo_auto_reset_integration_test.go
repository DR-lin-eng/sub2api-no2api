//go:build integration

package repository

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestOpenAIAutoResetScanAndRuntimePreservation(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	client := tx.Client()
	repo := newAccountRepositoryWithSQL(client, tx, nil)
	enabled := mustCreateAccount(t, client, &service.Account{Name: "auto-reset-enabled", Platform: "openai", Type: "oauth", Status: "active", Schedulable: true, Extra: map[string]any{"auto_reset_credit_enabled": true}})
	_ = mustCreateAccount(t, client, &service.Account{Name: "auto-reset-disabled", Platform: "openai", Type: "oauth", Status: "active", Schedulable: true})
	_ = mustCreateAccount(t, client, &service.Account{Name: "auto-reset-wrong-type", Platform: "openai", Type: "apikey", Status: "active", Schedulable: true, Extra: map[string]any{"auto_reset_credit_enabled": true}})
	ids, err := repo.ListOpenAIAutoResetAccountIDs(ctx, 0, 100)
	require.NoError(t, err)
	require.Contains(t, ids, enabled.ID)
	require.Len(t, ids, 1)
	ids, err = repo.ListOpenAIAutoResetAccountIDs(ctx, enabled.ID, 100)
	require.NoError(t, err)
	require.Empty(t, ids)
	stale, err := repo.GetByID(ctx, enabled.ID)
	require.NoError(t, err)
	state := map[string]any{"status": "resetting", "attempt_cycle_hash": "cycle", "attempt_credit_hash": "credit"}
	require.NoError(t, repo.UpdateExtra(ctx, enabled.ID, map[string]any{"codex_auto_reset_credit_state": state}))
	stale.Name = "stale edit"
	require.NoError(t, repo.Update(ctx, stale))
	got, err := repo.GetByID(ctx, enabled.ID)
	require.NoError(t, err)
	require.Equal(t, state, got.Extra["codex_auto_reset_credit_state"])
	payload := filterSchedulerExtra(got.Extra)
	require.Equal(t, state, payload["codex_auto_reset_credit_state"])
	require.Equal(t, true, payload["auto_reset_credit_enabled"])
}
