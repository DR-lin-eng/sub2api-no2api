//go:build unit

package subscription

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestBulkSubscriptionActionValidate(t *testing.T) {
	require.Error(t, (&BulkSubscriptionActionInput{Action: BulkSubscriptionActionRevoke}).Validate())
	ids := make([]int64, MaxBulkSubscriptionActions+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	require.Error(t, (&BulkSubscriptionActionInput{SubscriptionIDs: ids, Action: BulkSubscriptionActionRevoke}).Validate())
	require.Error(t, (&BulkSubscriptionActionInput{SubscriptionIDs: []int64{0}, Action: BulkSubscriptionActionRevoke}).Validate())
	require.Error(t, (&BulkSubscriptionActionInput{SubscriptionIDs: []int64{1}, Action: BulkSubscriptionActionExtend}).Validate())
	require.Error(t, (&BulkSubscriptionActionInput{SubscriptionIDs: []int64{1}, Action: BulkSubscriptionActionResetQuota}).Validate())
	require.Error(t, (&BulkSubscriptionActionInput{SubscriptionIDs: []int64{1}, Action: "delete"}).Validate())
	require.NoError(t, (&BulkSubscriptionActionInput{SubscriptionIDs: []int64{1}, Action: BulkSubscriptionActionExtend, Days: -3}).Validate())
	require.NoError(t, (&BulkSubscriptionActionInput{SubscriptionIDs: []int64{1}, Action: BulkSubscriptionActionResetQuota, Weekly: true}).Validate())
}

func TestBulkSubscriptionActionRevokeDeduplicatesAndReportsItemFailures(t *testing.T) {
	repo := &revokeCacheUserSubRepoStub{sub: &domain.UserSubscription{
		ID: 1, UserID: 10, GroupID: 20, Status: domain.SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour),
	}}
	svc := NewSubscriptionService(testutil.GroupRepoNoop{}, repo, nil, nil, &config.Config{})
	t.Cleanup(svc.Stop)

	result, err := svc.BulkSubscriptionAction(context.Background(), &BulkSubscriptionActionInput{
		SubscriptionIDs: []int64{1, 2, 1},
		Action:          BulkSubscriptionActionRevoke,
	})
	require.NoError(t, err)
	require.True(t, repo.deleted)
	require.Equal(t, 1, result.SuccessCount)
	require.Equal(t, 1, result.FailedCount)
	require.Equal(t, []BulkSubscriptionActionItemResult{
		{SubscriptionID: 1, Success: true},
		{SubscriptionID: 2, Success: false, Error: result.Results[1].Error},
	}, result.Results)
	require.NotEmpty(t, result.Results[1].Error)
}

func TestBulkSubscriptionActionStopsWhenContextCanceled(t *testing.T) {
	repo := &revokeCacheUserSubRepoStub{sub: &domain.UserSubscription{ID: 1, UserID: 10, GroupID: 20}}
	svc := NewSubscriptionService(testutil.GroupRepoNoop{}, repo, nil, nil, &config.Config{})
	t.Cleanup(svc.Stop)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := svc.BulkSubscriptionAction(ctx, &BulkSubscriptionActionInput{
		SubscriptionIDs: []int64{1},
		Action:          BulkSubscriptionActionRevoke,
	})
	require.NoError(t, err)
	require.False(t, repo.deleted)
	require.Equal(t, context.Canceled.Error(), result.Results[0].Error)
}
