//go:build unit

package admin

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

// rpmUserRepoStub 复用 admin_service_update_balance_test.go 的基础 stub 结构，
// 只在 Update 时把入参克隆一份，便于断言修改后的 RPMLimit。
type rpmUserRepoStub struct {
	*testutil.UserRepoStub
	lastUpdated *domain.User
	lastFields  domain.UserUpdateFields
}

func (s *rpmUserRepoStub) Update(_ context.Context, user *domain.User, fields domain.UserUpdateFields) error {
	s.lastFields = fields
	if user == nil {
		return nil
	}
	clone := *user
	s.lastUpdated = &clone
	if s.UserRepoStub != nil {
		s.UserRepoStub.User = &clone
	}
	return nil
}

func TestAdminService_UpdateUser_InvalidatesAuthCacheOnRPMLimitChange(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "u@example.com", RPMLimit: 10}}
	repo := &rpmUserRepoStub{UserRepoStub: base}
	invalidator := &testutil.AuthCacheInvalidatorStub{}
	svc := &adminServiceImpl{
		userRepo:             repo,
		redeemCodeRepo:       &testutil.RedeemRepoStub{},
		authCacheInvalidator: invalidator,
	}

	newRPM := 60
	updated, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{
		RPMLimit: &newRPM,
	})
	require.NoError(t, err)
	require.NotNil(t, updated)
	require.Equal(t, 60, updated.RPMLimit)
	require.Equal(t, domain.UserUpdateFields{RPMLimit: true}, repo.lastFields)
	require.Equal(t, []int64{42}, invalidator.UserIDs, "仅修改 RPMLimit 也应失效 API Key 认证缓存")
}

func TestAdminService_UpdateUser_NoInvalidateWhenRPMLimitUnchanged(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "u@example.com", RPMLimit: 10, Username: "old"}}
	repo := &rpmUserRepoStub{UserRepoStub: base}
	invalidator := &testutil.AuthCacheInvalidatorStub{}
	svc := &adminServiceImpl{
		userRepo:             repo,
		redeemCodeRepo:       &testutil.RedeemRepoStub{},
		authCacheInvalidator: invalidator,
	}

	newName := "new"
	sameRPM := 10
	_, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{
		Username: &newName,
		RPMLimit: &sameRPM,
	})
	require.NoError(t, err)
	require.Empty(t, invalidator.UserIDs, "只改 username 不应触发认证缓存失效")
}

func TestAdminService_UpdateUser_InvalidatesAuthCacheOnSchedulingTierChange(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "u@example.com", SchedulingTier: domain.RequestSchedulingTierNormal}}
	repo := &rpmUserRepoStub{UserRepoStub: base}
	invalidator := &testutil.AuthCacheInvalidatorStub{}
	svc := &adminServiceImpl{
		userRepo:             repo,
		redeemCodeRepo:       &testutil.RedeemRepoStub{},
		authCacheInvalidator: invalidator,
	}
	tier := domain.RequestSchedulingTierLow

	updated, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{SchedulingTier: &tier})

	require.NoError(t, err)
	require.Equal(t, domain.RequestSchedulingTierLow, updated.SchedulingTier)
	require.Equal(t, domain.UserUpdateFields{SchedulingTier: true}, repo.lastFields)
	require.Equal(t, []int64{42}, invalidator.UserIDs)
}
