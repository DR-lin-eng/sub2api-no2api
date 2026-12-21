package identity

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestImagePrice8KAuthSnapshot(t *testing.T) {
	svc := &APIKeyService{}
	for _, price := range []*float64{nil, new(float64), new(0.3402)} {
		group := &domain.Group{ID: 5, ImagePrice8K: price, Status: domain.StatusActive, Platform: domain.PlatformGemini}
		saved := svc.SnapshotFromAPIKey(t.Context(), &domain.APIKey{ID: 1, User: &domain.User{ID: 3}, Group: group, GroupID: &group.ID})
		require.Equal(t, apiKeyAuthSnapshotVersion, saved.Version)
		require.Equal(t, price, svc.SnapshotToAPIKey("fixture", saved).Group.ImagePrice8K)
		require.Equal(t, price, apiKeyGroupFromAuthSnapshot(apiKeyAuthGroupSnapshotFromGroup(group)).ImagePrice8K)
	}
}
