//go:build unit

package identity

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

func TestCanBindGroupRestrictPublicGroups(t *testing.T) {
	open := &domain.User{AllowedGroups: []int64{2}}
	require.True(t, open.CanBindGroup(1, false))
	require.False(t, open.CanBindGroup(3, true))
	require.True(t, open.CanBindGroup(2, true))

	restricted := &domain.User{AllowedGroups: []int64{2, 4}, RestrictPublicGroups: true}
	require.False(t, restricted.CanBindGroup(1, false))
	require.True(t, restricted.CanBindGroup(4, false))
	require.True(t, restricted.CanBindGroup(2, true))
	require.False(t, restricted.CanBindGroup(3, true))
}

type restrictedVisibilityUserRepo struct{ ports.UserRepository }

func (restrictedVisibilityUserRepo) GetByID(context.Context, int64) (*domain.User, error) {
	return &domain.User{AllowedGroups: []int64{5}, RestrictPublicGroups: true}, nil
}

func TestGetUserGroupVisibilityReportsRestriction(t *testing.T) {
	s := &APIKeyService{userRepo: restrictedVisibilityUserRepo{}}
	allowed, restricted, err := s.GetUserGroupVisibility(context.Background(), 1)
	require.NoError(t, err)
	require.True(t, restricted)
	require.Equal(t, map[int64]struct{}{5: {}}, allowed)
}

func TestAPIKeyAuthSnapshotKeepsRestrictPublicGroups(t *testing.T) {
	s := &APIKeyService{}
	groupID := int64(9)
	key := &domain.APIKey{ID: 1, Key: "k", UserID: 2, GroupID: &groupID, Status: domain.StatusActive,
		User:  &domain.User{ID: 2, Status: domain.StatusActive, AllowedGroups: []int64{9}, RestrictPublicGroups: true},
		Group: &domain.Group{ID: 9, Status: domain.StatusActive, Platform: domain.PlatformOpenAI, SubscriptionType: domain.SubscriptionTypeStandard}}
	snap := s.SnapshotFromAPIKey(context.Background(), key)
	require.True(t, snap.User.RestrictPublicGroups)
	restored := s.SnapshotToAPIKey("k", snap)
	require.True(t, restored.User.RestrictPublicGroups)
	require.True(t, restored.User.CanBindGroup(9, false))
	require.False(t, restored.User.CanBindGroup(10, false))
}
