//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionBulkActionReceiptsSurviveRetryAndRollBackFailures(t *testing.T) {
	ctx := t.Context()
	client := testEntClient(t)
	fixture := uuid.NewString()
	user, err := client.User.Create().SetEmail(fixture + "@example.invalid").SetPasswordHash("fixture").Save(ctx)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(context.Background(), "DELETE FROM users WHERE id = $1", user.ID)
		require.NoError(t, err)
	})
	group, err := client.Group.Create().SetName(fixture).Save(ctx)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(context.Background(), "DELETE FROM groups WHERE id = $1", group.ID)
		require.NoError(t, err)
	})
	initial := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	repo := NewUserSubscriptionRepository(client)
	sub := &service.UserSubscription{UserID: user.ID, GroupID: group.ID, Status: service.SubscriptionStatusActive, ExpiresAt: initial}
	require.NoError(t, repo.Create(ctx, sub))
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(context.Background(), "DELETE FROM subscription_bulk_action_receipts WHERE subscription_id = $1", sub.ID)
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(context.Background(), "DELETE FROM user_subscriptions WHERE id = $1", sub.ID)
		require.NoError(t, err)
	})

	request := service.BulkSubscriptionActionInput{
		SubscriptionIDs: []int64{sub.ID}, Action: service.BulkSubscriptionActionExtend, Days: 1,
		OperationID: service.HashIdempotencyKey(fixture),
	}
	for range 2 {
		// A new service has no in-memory batch result to replay.
		svc := service.NewSubscriptionService(nil, repo, nil, client, nil)
		result, err := svc.BulkSubscriptionAction(ctx, &request)
		require.NoError(t, err)
		require.Equal(t, 1, result.SuccessCount)
		got, err := repo.GetByID(ctx, sub.ID)
		require.NoError(t, err)
		require.True(t, got.ExpiresAt.Equal(initial.AddDate(0, 0, 1)))
	}

	request.OperationID = service.HashIdempotencyKey(fixture + ":failed")
	request.Days = -10
	for range 2 {
		svc := service.NewSubscriptionService(nil, repo, nil, client, nil)
		result, err := svc.BulkSubscriptionAction(ctx, &request)
		require.NoError(t, err)
		require.Equal(t, 1, result.FailedCount, "a failed change cannot leave a completed receipt")
	}
}
