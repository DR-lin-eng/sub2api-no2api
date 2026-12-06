package service

import (
	"context"
	"testing"

	appadmin "github.com/DR-lin-eng/sub2api-no2api/internal/application/admin"
	"github.com/stretchr/testify/require"
)

func TestImageCountBillingGroupCloneAndCache(t *testing.T) {
	group := &Group{ID: 908, Platform: PlatformOpenAI, Hydrated: true, AllowImageGeneration: true, ImageCountBilling: true}
	require.True(t, appadmin.CloneGroupForDuplicate(group, "fixture-operation").ImageCountBilling)
	svc := &APIKeyService{}
	snapshot := svc.SnapshotFromAPIKey(context.Background(), &APIKey{ID: 8, User: &User{ID: 8}, GroupID: &group.ID, Group: group})
	require.NotNil(t, snapshot.Group)
	require.True(t, snapshot.Group.ImageCountBilling)
	restored := svc.SnapshotToAPIKey("fixture-key", snapshot)
	require.True(t, restored.Group.ImageCountBilling)
	require.Greater(t, snapshot.Version, 25)
}
