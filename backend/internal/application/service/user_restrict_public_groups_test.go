//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCanBindGroupRestrictPublicGroups(t *testing.T) {
	open := &User{AllowedGroups: []int64{2}}
	require.True(t, open.CanBindGroup(1, false))
	require.False(t, open.CanBindGroup(3, true))
	require.True(t, open.CanBindGroup(2, true))

	restricted := &User{AllowedGroups: []int64{2, 4}, RestrictPublicGroups: true}
	require.False(t, restricted.CanBindGroup(1, false))
	require.True(t, restricted.CanBindGroup(4, false))
	require.True(t, restricted.CanBindGroup(2, true))
	require.False(t, restricted.CanBindGroup(3, true))
}

type restrictedVisibilityUserRepo struct{ UserRepository }

func (restrictedVisibilityUserRepo) GetByID(context.Context, int64) (*User, error) {
	return &User{AllowedGroups: []int64{5}, RestrictPublicGroups: true}, nil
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
	key := &APIKey{ID: 1, Key: "k", UserID: 2, GroupID: &groupID, Status: StatusActive,
		User:  &User{ID: 2, Status: StatusActive, AllowedGroups: []int64{9}, RestrictPublicGroups: true},
		Group: &Group{ID: 9, Status: StatusActive, Platform: PlatformOpenAI, SubscriptionType: SubscriptionTypeStandard}}
	snap := s.snapshotFromAPIKey(context.Background(), key)
	require.True(t, snap.User.RestrictPublicGroups)
	restored := s.snapshotToAPIKey("k", snap)
	require.True(t, restored.User.RestrictPublicGroups)
	require.True(t, restored.User.CanBindGroup(9, false))
	require.False(t, restored.User.CanBindGroup(10, false))
}
