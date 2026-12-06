//go:build unit

package admin

import (
	"context"
	"fmt"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestAdminService_CreateUser_DoesNotReturnPartialSuccessFromEmailIdentityResync(t *testing.T) {
	repo := &testutil.EmailSyncRepoStub{
		NextID:    55,
		EnsureErr: fmt.Errorf("unexpected email resync"),
	}
	svc := &adminServiceImpl{userRepo: repo}

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "admin-created@example.com",
		Password: "strong-pass",
	})
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, int64(55), user.ID)
	require.Empty(t, repo.EnsureCalls)
	require.Empty(t, repo.ReplaceCalls)
}

func TestAdminService_UpdateUser_DoesNotReturnPartialSuccessFromEmailIdentityResync(t *testing.T) {
	repo := &testutil.EmailSyncRepoStub{
		User: &domain.User{
			ID:          91,
			Email:       "before@example.com",
			Role:        domain.RoleUser,
			Status:      domain.StatusActive,
			Concurrency: 3,
		},
		ReplaceErr: fmt.Errorf("unexpected email resync"),
	}
	svc := &adminServiceImpl{userRepo: repo}

	updated, err := svc.UpdateUser(context.Background(), 91, &UpdateUserInput{
		Email: "after@example.com",
	})
	require.NoError(t, err)
	require.NotNil(t, updated)
	require.Equal(t, "after@example.com", updated.Email)
	require.Empty(t, repo.ReplaceCalls)
	require.Empty(t, repo.EnsureCalls)
}
