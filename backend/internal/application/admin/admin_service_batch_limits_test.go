//go:build unit

package admin

import (
	"context"
	"errors"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type batchLimitsUserRepoStub struct {
	*testutil.UserRepoStub
	calls          int
	userIDs        []int64
	concurrency    *int
	rpmLimit       *int
	schedulingTier *domain.RequestSchedulingTier
	affected       int
	err            error
}

func (s *batchLimitsUserRepoStub) BatchUpdateLimits(_ context.Context, userIDs []int64, concurrency, rpmLimit *int, schedulingTier *domain.RequestSchedulingTier) (int, error) {
	s.calls++
	s.userIDs = append([]int64(nil), userIDs...)
	s.concurrency = cloneBatchLimitValue(concurrency)
	s.rpmLimit = cloneBatchLimitValue(rpmLimit)
	if schedulingTier != nil {
		cloned := *schedulingTier
		s.schedulingTier = &cloned
	}
	return s.affected, s.err
}

func cloneBatchLimitValue(value *int) *int {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func TestAdminServiceBatchUpdateLimitsPassesOnlyProvidedFields(t *testing.T) {
	concurrency := 0
	repo := &batchLimitsUserRepoStub{
		UserRepoStub: &testutil.UserRepoStub{},
		affected:     2,
	}
	invalidator := &testutil.AuthCacheInvalidatorStub{}
	service := &adminServiceImpl{userRepo: repo, authCacheInvalidator: invalidator}

	affected, err := service.BatchUpdateLimits(
		context.Background(),
		[]int64{3, 0, 3, 7, -1},
		&concurrency,
		nil,
		nil,
		99,
	)

	require.NoError(t, err)
	require.Equal(t, 2, affected)
	require.Equal(t, []int64{3, 7}, repo.userIDs)
	require.Equal(t, pointerToInt(0), repo.concurrency)
	require.Nil(t, repo.rpmLimit)
	require.Equal(t, []int64{3, 7}, invalidator.UserIDs)
}

func TestAdminServiceBatchUpdateLimitsPassesSchedulingTierAndInvalidatesCache(t *testing.T) {
	tier := domain.RequestSchedulingTierPriority
	repo := &batchLimitsUserRepoStub{
		UserRepoStub: &testutil.UserRepoStub{},
		affected:     2,
	}
	invalidator := &testutil.AuthCacheInvalidatorStub{}
	service := &adminServiceImpl{userRepo: repo, authCacheInvalidator: invalidator}

	affected, err := service.BatchUpdateLimits(
		context.Background(),
		[]int64{3, 7},
		nil,
		nil,
		&tier,
		99,
	)

	require.NoError(t, err)
	require.Equal(t, 2, affected)
	require.Equal(t, pointerToTier(domain.RequestSchedulingTierPriority), repo.schedulingTier)
	require.Equal(t, []int64{3, 7}, invalidator.UserIDs)
}

func TestAdminServiceBatchUpdateLimitsDoesNotInvalidateCacheOnRepositoryError(t *testing.T) {
	rpmLimit := 60
	repo := &batchLimitsUserRepoStub{
		UserRepoStub: &testutil.UserRepoStub{},
		err:          errors.New("database unavailable"),
	}
	invalidator := &testutil.AuthCacheInvalidatorStub{}
	service := &adminServiceImpl{userRepo: repo, authCacheInvalidator: invalidator}

	affected, err := service.BatchUpdateLimits(context.Background(), []int64{1, 2}, nil, &rpmLimit, nil, 99)

	require.EqualError(t, err, "database unavailable")
	require.Zero(t, affected)
	require.Empty(t, invalidator.UserIDs)
}

func TestAdminServiceBatchUpdateLimitsRequiresAField(t *testing.T) {
	repo := &batchLimitsUserRepoStub{UserRepoStub: &testutil.UserRepoStub{}}
	service := &adminServiceImpl{userRepo: repo, authCacheInvalidator: &testutil.AuthCacheInvalidatorStub{}}

	affected, err := service.BatchUpdateLimits(context.Background(), []int64{1}, nil, nil, nil, 99)

	require.Error(t, err)
	require.Zero(t, affected)
	require.Zero(t, repo.calls)
}

func pointerToInt(value int) *int {
	return &value
}

func pointerToTier(value domain.RequestSchedulingTier) *domain.RequestSchedulingTier {
	return &value
}
