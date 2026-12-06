//go:build unit

package redeem

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRedeemService_BatchUpdate_PartialFields(t *testing.T) {
	status := domain.StatusDisabled
	notes := "maintenance window"
	expiresAt := time.Now().UTC().Add(24 * time.Hour)
	repo := &testutil.RedeemRepoStub{}
	svc := &RedeemService{redeemRepo: repo}

	result, err := svc.BatchUpdate(context.Background(), &RedeemCodeBatchUpdateInput{
		IDs: []int64{1, 2, 2},
		Fields: domain.RedeemCodeBatchUpdateFields{
			Status:    &status,
			ExpiresAt: domain.NullableTimeUpdate{Set: true, Value: &expiresAt},
			Notes:     &notes,
		},
	})

	require.NoError(t, err)
	require.Equal(t, int64(2), result.Updated)
	require.True(t, repo.BatchUpdateCalled)
	require.Equal(t, []int64{1, 2}, repo.BatchUpdateIDs)
	require.Equal(t, &status, repo.BatchUpdateFields.Status)
	require.True(t, repo.BatchUpdateFields.ExpiresAt.Set)
	require.WithinDuration(t, expiresAt, *repo.BatchUpdateFields.ExpiresAt.Value, time.Second)
	require.Equal(t, &notes, repo.BatchUpdateFields.Notes)
	require.False(t, repo.BatchUpdateFields.GroupID.Set)
	require.Nil(t, repo.BatchUpdateFields.Type)
	require.Nil(t, repo.BatchUpdateFields.Value)
}

func TestRedeemService_BatchUpdate_RejectsInvalidID(t *testing.T) {
	repo := &testutil.RedeemRepoStub{}
	svc := &RedeemService{redeemRepo: repo}
	notes := "bad id"

	result, err := svc.BatchUpdate(context.Background(), &RedeemCodeBatchUpdateInput{
		IDs:    []int64{1, 0},
		Fields: domain.RedeemCodeBatchUpdateFields{Notes: &notes},
	})

	require.Nil(t, result)
	require.Error(t, err)
	require.True(t, infraerrors.IsBadRequest(err))
	require.False(t, repo.BatchUpdateCalled)
}

func TestRedeemService_BatchUpdate_RejectsCoreFieldsForUsedCodes(t *testing.T) {
	repo := &testutil.RedeemRepoStub{}
	svc := &RedeemService{redeemRepo: repo}
	newValue := 100.0

	result, err := svc.BatchUpdate(context.Background(), &RedeemCodeBatchUpdateInput{
		IDs: []int64{42},
		Fields: domain.RedeemCodeBatchUpdateFields{
			Value: &newValue,
		},
	})

	require.Nil(t, result)
	require.Error(t, err)
	require.True(t, infraerrors.IsBadRequest(err))
	require.False(t, repo.BatchUpdateCalled)
}
