//go:build unit

package identity

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthSnapshotRecordsResolvedRPMOverrideGroup(t *testing.T) {
	groupID := int64(10)
	newKey := func() *domain.APIKey {
		return &domain.APIKey{ID: 2, UserID: 1, GroupID: &groupID, Status: domain.StatusActive,
			User: &domain.User{ID: 1, Status: domain.StatusActive}}
	}

	svc := &APIKeyService{userGroupRateRepo: &testutil.RpmOverrideRepoStub{}}
	snapshot := svc.SnapshotFromAPIKey(context.Background(), newKey())
	require.Nil(t, snapshot.User.UserGroupRPMOverride)
	require.Equal(t, groupID, snapshot.User.UserGroupRPMOverrideGroupID)
	payload, err := json.Marshal(&domain.APIKeyAuthCacheEntry{Snapshot: snapshot})
	require.NoError(t, err)
	var restored domain.APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &restored))
	materialized, used, err := svc.ApplyAuthCacheEntry("k", &restored)
	require.NoError(t, err)
	require.True(t, used)
	require.Equal(t, groupID, materialized.User.UserGroupRPMOverrideGroupID)

	failing := &APIKeyService{userGroupRateRepo: &testutil.RpmOverrideRepoStub{Err: errors.New("db down")}}
	snapshot = failing.SnapshotFromAPIKey(context.Background(), newKey())
	require.Zero(t, snapshot.User.UserGroupRPMOverrideGroupID, "查询失败时必须保留回源")
}
