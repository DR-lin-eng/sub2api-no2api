//go:build unit

package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type plazaVisibilityUserRepo struct{ ports.UserRepository }

func (plazaVisibilityUserRepo) GetByID(context.Context, int64) (*domain.User, error) {
	return &domain.User{AllowedGroups: []int64{1, 2}}, nil
}

type plazaVisibilitySubRepo struct {
	ports.UserSubscriptionRepository
	err error
}

func (r plazaVisibilitySubRepo) ListActiveByUserID(context.Context, int64) ([]domain.UserSubscription, error) {
	return []domain.UserSubscription{{GroupID: 2}, {GroupID: 3}}, r.err
}

func TestPlazaVisibilityIncludesActiveSubscriptionsAndPreservesExplicitGrants(t *testing.T) {
	s := &APIKeyService{userRepo: plazaVisibilityUserRepo{}, userSubRepo: plazaVisibilitySubRepo{}}
	got, err := s.GetUserAllowedGroupIDSet(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, map[int64]struct{}{1: {}, 2: {}, 3: {}}, got)
	s.userSubRepo = plazaVisibilitySubRepo{err: errors.New("db unavailable")}
	_, err = s.GetUserAllowedGroupIDSet(context.Background(), 1)
	require.Error(t, err)
}
