//go:build unit

package admin

import (
	"context"
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestAdminService_CreateUser_WithAdminRole(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 30}
	svc := &adminServiceImpl{userRepo: repo}

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "admin@test.com",
		Password: "strong-pass",
		Role:     domain.RoleAdmin,
	})
	require.NoError(t, err)
	require.Equal(t, domain.RoleAdmin, user.Role)
}

func TestAdminService_CreateUser_DefaultsToUserRole(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 31}
	svc := &adminServiceImpl{userRepo: repo}

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "plain@test.com",
		Password: "strong-pass",
	})
	require.NoError(t, err)
	require.Equal(t, domain.RoleUser, user.Role)
}

func TestAdminService_CreateUser_InvalidRoleRejected(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 32}
	svc := &adminServiceImpl{userRepo: repo}

	_, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "bad@test.com",
		Password: "strong-pass",
		Role:     "superuser",
	})
	require.Error(t, err)
	require.Empty(t, repo.Created, "非法角色不应写入用户")
}

func TestAdminService_UpdateUser_PromoteToAdmin(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "u@example.com", Role: domain.RoleUser}}
	repo := &rpmUserRepoStub{UserRepoStub: base}
	invalidator := &testutil.AuthCacheInvalidatorStub{}
	svc := &adminServiceImpl{
		userRepo:             repo,
		redeemCodeRepo:       &testutil.RedeemRepoStub{},
		authCacheInvalidator: invalidator,
	}

	updated, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{Role: domain.RoleAdmin})
	require.NoError(t, err)
	require.Equal(t, domain.RoleAdmin, updated.Role)
	require.Equal(t, []int64{42}, invalidator.UserIDs, "角色变更应失效认证缓存")
}

func TestAdminService_UpdateUser_RoleOmittedKeepsExisting(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "u@example.com", Role: domain.RoleAdmin}}
	repo := &rpmUserRepoStub{UserRepoStub: base}
	svc := &adminServiceImpl{userRepo: repo, redeemCodeRepo: &testutil.RedeemRepoStub{}}

	newName := "renamed"
	updated, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{Username: &newName})
	require.NoError(t, err)
	require.Equal(t, domain.RoleAdmin, updated.Role, "未提供 role 时不应改变现有角色")
}

func TestAdminService_UpdateUser_InvalidRoleRejected(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "u@example.com", Role: domain.RoleUser}}
	repo := &rpmUserRepoStub{UserRepoStub: base}
	svc := &adminServiceImpl{userRepo: repo, redeemCodeRepo: &testutil.RedeemRepoStub{}}

	_, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{Role: "root"})
	require.Error(t, err)
	require.Nil(t, repo.lastUpdated, "非法角色不应触发持久化")
}

// roleGuardUserRepoStub 在 rpmUserRepoStub 之上提供可控的管理员计数，
// 用于测试"最后一个管理员不可降级"守卫。
type roleGuardUserRepoStub struct {
	*rpmUserRepoStub
	adminTotal int64
	listCalls  int
}

func (s *roleGuardUserRepoStub) ListWithFilters(_ context.Context, _ pagination.PaginationParams, _ domain.UserListFilters) ([]domain.User, *pagination.PaginationResult, error) {
	s.listCalls++
	return nil, &pagination.PaginationResult{Total: s.adminTotal}, nil
}

func TestAdminService_UpdateUser_DemoteLastAdminRejected(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "a@example.com", Role: domain.RoleAdmin}}
	repo := &roleGuardUserRepoStub{rpmUserRepoStub: &rpmUserRepoStub{UserRepoStub: base}, adminTotal: 1}
	svc := &adminServiceImpl{userRepo: repo, redeemCodeRepo: &testutil.RedeemRepoStub{}}

	_, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{Role: domain.RoleUser})
	require.Error(t, err)
	require.Contains(t, err.Error(), "last admin")
	require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
	require.Equal(t, "LAST_ADMIN_DEMOTE_FORBIDDEN", infraerrors.Reason(err))
	require.Nil(t, repo.lastUpdated, "最后一个管理员不应被降级持久化")
	require.Equal(t, 1, repo.listCalls, "降级路径应触发管理员计数")
}

func TestAdminService_UpdateUser_DisableAdminReturnsClientError(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "a@example.com", Role: domain.RoleAdmin}}
	repo := &rpmUserRepoStub{UserRepoStub: base}
	svc := &adminServiceImpl{userRepo: repo, redeemCodeRepo: &testutil.RedeemRepoStub{}}

	_, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{Status: domain.StatusDisabled})
	require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
	require.Equal(t, "ADMIN_DISABLE_FORBIDDEN", infraerrors.Reason(err))
	require.Nil(t, repo.lastUpdated)
}

func TestAdminService_UpdateUser_DemoteAdminAllowedWhenOthersExist(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "a@example.com", Role: domain.RoleAdmin}}
	repo := &roleGuardUserRepoStub{rpmUserRepoStub: &rpmUserRepoStub{UserRepoStub: base}, adminTotal: 2}
	invalidator := &testutil.AuthCacheInvalidatorStub{}
	svc := &adminServiceImpl{
		userRepo:             repo,
		redeemCodeRepo:       &testutil.RedeemRepoStub{},
		authCacheInvalidator: invalidator,
	}

	updated, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{Role: domain.RoleUser})
	require.NoError(t, err)
	require.Equal(t, domain.RoleUser, updated.Role)
	require.NotNil(t, repo.lastUpdated)
	require.Equal(t, domain.RoleUser, repo.lastUpdated.Role, "存在其他管理员时允许降级")
}

func TestAdminService_UpdateUser_PromoteDoesNotCountAdmins(t *testing.T) {
	base := &testutil.UserRepoStub{User: &domain.User{ID: 42, Email: "u@example.com", Role: domain.RoleUser}}
	repo := &roleGuardUserRepoStub{rpmUserRepoStub: &rpmUserRepoStub{UserRepoStub: base}, adminTotal: 1}
	svc := &adminServiceImpl{
		userRepo:             repo,
		redeemCodeRepo:       &testutil.RedeemRepoStub{},
		authCacheInvalidator: &testutil.AuthCacheInvalidatorStub{},
	}

	updated, err := svc.UpdateUser(context.Background(), 42, &UpdateUserInput{Role: domain.RoleAdmin})
	require.NoError(t, err)
	require.Equal(t, domain.RoleAdmin, updated.Role)
	require.Equal(t, 0, repo.listCalls, "升级路径不应触发管理员计数")
}
