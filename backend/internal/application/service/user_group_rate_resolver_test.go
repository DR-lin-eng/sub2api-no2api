package service

import (
	"context"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	gocache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

type userGroupRateResolverRepoStub struct {
	UserGroupRateRepository

	rate  *float64
	err   error
	calls int
}

func (s *userGroupRateResolverRepoStub) GetByUserAndGroup(ctx context.Context, userID, groupID int64) (*float64, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return s.rate, nil
}

func TestUserGroupRateResolverResolve_InvalidCacheEntryLoadsRepoAndCaches(t *testing.T) {
	resetGatewayHotpathStatsForTest()

	rate := 1.7
	repo := &userGroupRateResolverRepoStub{rate: &rate}
	cache := gocache.New(time.Minute, time.Minute)
	cache.Set("101:202", "bad-cache", time.Minute)
	resolver := appbilling.NewUserGroupRateResolver(repo, cache, time.Minute, nil, "service.test")

	got := resolver.Resolve(context.Background(), 101, 202, 1.2)
	require.Equal(t, rate, got)
	require.Equal(t, 1, repo.calls)

	cached, ok := cache.Get("101:202")
	require.True(t, ok)
	require.Equal(t, rate, cached)

	hit, miss, load, _, fallback := gatewaycore.GatewayUserGroupRateCacheStats()
	require.Equal(t, int64(0), hit)
	require.Equal(t, int64(1), miss)
	require.Equal(t, int64(1), load)
	require.Equal(t, int64(0), fallback)
}

func TestAPIKeyServiceGetAuthenticatedAPIKeyGroupRate_GroupDefault(t *testing.T) {
	svc := identity.NewAPIKeyService(nil, nil, nil, nil, nil, nil, nil)
	groupID := int64(202)
	apiKey := &APIKey{
		ID:      11,
		UserID:  101,
		GroupID: &groupID,
		Group: &Group{
			ID:             groupID,
			Name:           "default",
			Platform:       PlatformAnthropic,
			RateMultiplier: 1.25,
		},
	}

	got, err := svc.GetAuthenticatedAPIKeyGroupRate(context.Background(), apiKey)
	require.NoError(t, err)
	require.Equal(t, int64(11), got.APIKeyID)
	require.Equal(t, groupID, got.GroupID)
	require.Equal(t, "default", got.GroupName)
	require.Equal(t, PlatformAnthropic, got.Platform)
	require.Equal(t, 1.25, got.RateMultiplier)
	require.Equal(t, 1.25, got.GroupRateMultiplier)
	require.Nil(t, got.UserRateMultiplier)
	require.Equal(t, "group_default", got.Source)
}

func TestAPIKeyServiceGetAuthenticatedAPIKeyGroupRate_UserOverride(t *testing.T) {
	rate := 1.8
	repo := &userGroupRateResolverRepoStub{rate: &rate}
	svc := identity.NewAPIKeyService(nil, nil, nil, nil, repo, nil, nil)
	groupID := int64(202)
	apiKey := &APIKey{
		ID:      11,
		UserID:  101,
		GroupID: &groupID,
		Group: &Group{
			ID:             groupID,
			Name:           "vip",
			Platform:       PlatformOpenAI,
			RateMultiplier: 1.25,
		},
	}

	got, err := svc.GetAuthenticatedAPIKeyGroupRate(context.Background(), apiKey)
	require.NoError(t, err)
	require.Equal(t, 1, repo.calls)
	require.Equal(t, rate, got.RateMultiplier)
	require.Equal(t, 1.25, got.GroupRateMultiplier)
	require.NotNil(t, got.UserRateMultiplier)
	require.Equal(t, rate, *got.UserRateMultiplier)
	require.Equal(t, "user_group_rate", got.Source)
}

func TestAPIKeyServiceGetAuthenticatedAPIKeyGroupRate_NotBound(t *testing.T) {
	svc := identity.NewAPIKeyService(nil, nil, nil, nil, nil, nil, nil)

	_, err := svc.GetAuthenticatedAPIKeyGroupRate(context.Background(), &APIKey{ID: 11})
	require.ErrorIs(t, err, domain.ErrAPIKeyGroupNotBound)
}
