package identity

import (
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthSnapshot_PreservesDistillationPolicy(t *testing.T) {
	group := &domain.Group{ID: 31, Platform: domain.PlatformAnthropic, Status: domain.StatusActive, IsDistillationGroup: true}
	key := &domain.APIKey{
		ID: 10, UserID: 20, GroupID: &group.ID,
		User: &domain.User{ID: 20, Status: domain.StatusActive}, Group: group,
		GroupBindings: []domain.APIKeyRuntimeGroupBinding{{
			APIKeyGroupBinding: domain.APIKeyGroupBinding{GroupID: group.ID},
			Group:              group,
		}},
	}
	svc := &APIKeyService{}
	snapshot := svc.SnapshotFromAPIKey(t.Context(), key)
	wire, err := json.Marshal(snapshot)
	require.NoError(t, err)
	var restored domain.APIKeyAuthSnapshot
	require.NoError(t, json.Unmarshal(wire, &restored))
	materialized := svc.SnapshotToAPIKey("sk-test", &restored)
	require.True(t, materialized.Group.IsDistillationGroup)
	require.Len(t, materialized.GroupBindings, 1)
	require.True(t, materialized.GroupBindings[0].Group.IsDistillationGroup)
}

func TestAPIKeyAuthSnapshot_RejectsV24WithoutDistillationPolicy(t *testing.T) {
	key, hit, err := (&APIKeyService{}).ApplyAuthCacheEntry("sk-test", &domain.APIKeyAuthCacheEntry{
		Snapshot: &domain.APIKeyAuthSnapshot{Version: 24},
	})
	require.NoError(t, err)
	require.False(t, hit)
	require.Nil(t, key)
}
