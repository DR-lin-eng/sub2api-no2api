//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

func TestAffiliateRepository_WithdrawQuota_IdempotentDeduction(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	txCtx := dbent.NewTxContext(ctx, tx)
	client := tx.Client()
	repo := NewAffiliateRepository(client, integrationDB)

	newAffiliateUser := func(quota, frozen float64, frozenMatured bool) int64 {
		u := mustCreateUser(t, client, &service.User{
			Email:        fmt.Sprintf("affiliate-withdraw-%d@example.com", time.Now().UnixNano()),
			PasswordHash: "hash",
			Role:         service.RoleUser,
			Status:       service.StatusActive,
			Balance:      3,
			Concurrency:  5,
		})
		affCode := fmt.Sprintf("WD%010d", time.Now().UnixNano()%10_000_000_000)
		_, err := client.ExecContext(txCtx, `
INSERT INTO user_affiliates (user_id, aff_code, aff_quota, aff_frozen_quota, aff_history_quota, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, NOW(), NOW())`, u.ID, affCode, quota, frozen, quota+frozen)
		require.NoError(t, err)
		if frozen > 0 {
			frozenUntil := time.Now().Add(time.Hour)
			if frozenMatured {
				frozenUntil = time.Now().Add(-time.Hour)
			}
			_, err = client.ExecContext(txCtx, `
INSERT INTO user_affiliate_ledger (user_id, action, amount, frozen_until, created_at, updated_at)
VALUES ($1, 'accrue', $2, $3, NOW(), NOW())`, u.ID, frozen, frozenUntil)
			require.NoError(t, err)
		}
		return u.ID
	}

	userID := newAffiliateUser(10, 5, true)
	first, err := repo.WithdrawQuota(txCtx, userID, 12, "op-withdraw-a")
	require.NoError(t, err)
	require.False(t, first.Replayed)
	require.InDelta(t, 3.0, first.AvailableQuotaAfter, 1e-9, "matured frozen quota is thawed before deducting")
	require.InDelta(t, 0.0, first.FrozenQuotaAfter, 1e-9)
	require.InDelta(t, 15.0, first.HistoryQuotaAfter, 1e-9, "offline withdrawal keeps historical rebate")

	replay, err := repo.WithdrawQuota(txCtx, userID, 12, "op-withdraw-a")
	require.NoError(t, err)
	require.True(t, replay.Replayed)
	require.Equal(t, first.LedgerID, replay.LedgerID)
	require.InDelta(t, 3.0, replay.AvailableQuotaAfter, 1e-9)

	_, err = repo.WithdrawQuota(txCtx, userID, 1, "op-withdraw-a")
	require.ErrorIs(t, err, service.ErrIdempotencyKeyConflict)
	otherUser := newAffiliateUser(10, 0, false)
	_, err = repo.WithdrawQuota(txCtx, otherUser, 12, "op-withdraw-a")
	require.ErrorIs(t, err, service.ErrIdempotencyKeyConflict)

	_, err = repo.WithdrawQuota(txCtx, userID, 3.5, "op-withdraw-b")
	require.ErrorIs(t, err, service.ErrAffiliateQuotaInsufficient)

	require.InDelta(t, 3.0, querySingleFloat(t, txCtx, client,
		"SELECT aff_quota::double precision FROM user_affiliates WHERE user_id = $1", userID), 1e-9)
	require.InDelta(t, 3.0, querySingleFloat(t, txCtx, client,
		"SELECT balance::double precision FROM users WHERE id = $1", userID), 1e-9, "offline withdrawal never credits balance")
	require.Equal(t, 1, querySingleInt(t, txCtx, client,
		"SELECT COUNT(*) FROM user_affiliate_ledger WHERE user_id = $1 AND action = 'withdraw'", userID))

	pendingUser := newAffiliateUser(1, 5, false)
	_, err = repo.WithdrawQuota(txCtx, pendingUser, 2, "op-withdraw-c")
	require.ErrorIs(t, err, service.ErrAffiliateQuotaInsufficient, "unmatured frozen quota is not withdrawable")

	records, total, err := repo.ListAffiliateTransferRecords(txCtx, service.AffiliateRecordFilter{Page: 1, PageSize: 20, Search: fmt.Sprint(userID)})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "withdraw", records[0].Action)
	require.InDelta(t, 12.0, records[0].Amount, 1e-9)
}
