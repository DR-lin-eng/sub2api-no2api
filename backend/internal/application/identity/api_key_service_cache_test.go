//go:build unit

package identity

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

var errAuthCacheMiss = errors.New("auth cache miss")

type authRepoStub struct {
	getByKeyForAuth   func(ctx context.Context, key string) (*domain.APIKey, error)
	listKeysByUserID  func(ctx context.Context, userID int64) ([]string, error)
	listKeysByGroupID func(ctx context.Context, groupID int64) ([]string, error)
}

func (s *authRepoStub) Create(ctx context.Context, key *domain.APIKey) error {
	panic("unexpected Create call")
}

func (s *authRepoStub) GetByID(ctx context.Context, id int64) (*domain.APIKey, error) {
	panic("unexpected GetByID call")
}

func (s *authRepoStub) GetKeyAndOwnerID(ctx context.Context, id int64) (string, int64, error) {
	panic("unexpected GetKeyAndOwnerID call")
}

func (s *authRepoStub) GetByKey(ctx context.Context, key string) (*domain.APIKey, error) {
	panic("unexpected GetByKey call")
}

func (s *authRepoStub) GetByKeyForAuth(ctx context.Context, key string) (*domain.APIKey, error) {
	if s.getByKeyForAuth == nil {
		panic("unexpected GetByKeyForAuth call")
	}
	return s.getByKeyForAuth(ctx, key)
}

func (s *authRepoStub) Update(ctx context.Context, key *domain.APIKey, _ domain.APIKeyUpdateFields) error {
	panic("unexpected Update call")
}

func (s *authRepoStub) Delete(ctx context.Context, id int64) error {
	panic("unexpected Delete call")
}

func (s *authRepoStub) DeleteWithAudit(ctx context.Context, id int64) error {
	panic("unexpected DeleteWithAudit call")
}

func (s *authRepoStub) ListByUserID(ctx context.Context, userID int64, params pagination.PaginationParams, filters domain.APIKeyListFilters) ([]domain.APIKey, *pagination.PaginationResult, error) {
	panic("unexpected ListByUserID call")
}

func (s *authRepoStub) VerifyOwnership(ctx context.Context, userID int64, apiKeyIDs []int64) ([]int64, error) {
	panic("unexpected VerifyOwnership call")
}

func (s *authRepoStub) CountByUserID(ctx context.Context, userID int64) (int64, error) {
	panic("unexpected CountByUserID call")
}

func (s *authRepoStub) ExistsByKey(ctx context.Context, key string) (bool, error) {
	panic("unexpected ExistsByKey call")
}

func (s *authRepoStub) ListByGroupID(ctx context.Context, groupID int64, params pagination.PaginationParams) ([]domain.APIKey, *pagination.PaginationResult, error) {
	panic("unexpected ListByGroupID call")
}

func (s *authRepoStub) SearchAPIKeys(ctx context.Context, userID int64, keyword string, limit int) ([]domain.APIKey, error) {
	panic("unexpected SearchAPIKeys call")
}

func (s *authRepoStub) ClearGroupIDByGroupID(ctx context.Context, groupID int64) (int64, error) {
	panic("unexpected ClearGroupIDByGroupID call")
}

func (s *authRepoStub) UpdateGroupIDByUserAndGroup(ctx context.Context, userID, oldGroupID, newGroupID int64) (int64, error) {
	panic("unexpected UpdateGroupIDByUserAndGroup call")
}

func (s *authRepoStub) CountByGroupID(ctx context.Context, groupID int64) (int64, error) {
	panic("unexpected CountByGroupID call")
}

func (s *authRepoStub) ListKeysByUserID(ctx context.Context, userID int64) ([]string, error) {
	if s.listKeysByUserID == nil {
		panic("unexpected ListKeysByUserID call")
	}
	return s.listKeysByUserID(ctx, userID)
}

func (s *authRepoStub) ListKeysByGroupID(ctx context.Context, groupID int64) ([]string, error) {
	if s.listKeysByGroupID == nil {
		panic("unexpected ListKeysByGroupID call")
	}
	return s.listKeysByGroupID(ctx, groupID)
}

func (s *authRepoStub) IncrementQuotaUsed(ctx context.Context, id int64, amount float64) (float64, error) {
	panic("unexpected IncrementQuotaUsed call")
}

func (s *authRepoStub) UpdateLastUsed(ctx context.Context, id int64, usedAt time.Time) error {
	panic("unexpected UpdateLastUsed call")
}

func (s *authRepoStub) IncrementRateLimitUsage(ctx context.Context, id int64, cost float64) error {
	panic("unexpected IncrementRateLimitUsage call")
}

func (s *authRepoStub) ResetRateLimitWindows(ctx context.Context, id int64) error {
	panic("unexpected ResetRateLimitWindows call")
}

func (s *authRepoStub) GetRateLimitData(ctx context.Context, id int64) (*domain.APIKeyRateLimitData, error) {
	panic("unexpected GetRateLimitData call")
}

type authCacheStub struct {
	getAuthCache      func(ctx context.Context, key string) (*domain.APIKeyAuthCacheEntry, error)
	setAuthKeys       []string
	deleteAuthKeys    []string
	publishedAuthKeys []string
}

func (s *authCacheStub) GetCreateAttemptCount(ctx context.Context, userID int64) (int, error) {
	return 0, nil
}

func (s *authCacheStub) IncrementCreateAttemptCount(ctx context.Context, userID int64) error {
	return nil
}

func (s *authCacheStub) IncrementCreateCount(ctx context.Context, userID int64, window time.Duration) (int64, error) {
	return 1, nil
}

func (s *authCacheStub) IncrementDailyUsage(ctx context.Context, apiKey string) error {
	return nil
}

func (s *authCacheStub) SetDailyUsageExpiry(ctx context.Context, apiKey string, ttl time.Duration) error {
	return nil
}

func (s *authCacheStub) GetAuthCache(ctx context.Context, key string) (*domain.APIKeyAuthCacheEntry, error) {
	if s.getAuthCache == nil {
		return nil, errAuthCacheMiss
	}
	return s.getAuthCache(ctx, key)
}

func (s *authCacheStub) SetAuthCache(ctx context.Context, key string, entry *domain.APIKeyAuthCacheEntry, ttl time.Duration) error {
	s.setAuthKeys = append(s.setAuthKeys, key)
	return nil
}

func (s *authCacheStub) DeleteAuthCache(ctx context.Context, key string) error {
	s.deleteAuthKeys = append(s.deleteAuthKeys, key)
	return nil
}

func (s *authCacheStub) PublishAuthCacheInvalidation(ctx context.Context, cacheKey string) error {
	s.publishedAuthKeys = append(s.publishedAuthKeys, cacheKey)
	return nil
}

func (s *authCacheStub) SubscribeAuthCacheInvalidation(ctx context.Context, handler func(cacheKey string)) error {
	return nil
}

func TestAPIKeyService_GetByKey_UsesL2Cache(t *testing.T) {
	cache := &authCacheStub{}
	repo := &authRepoStub{
		getByKeyForAuth: func(ctx context.Context, key string) (*domain.APIKey, error) {
			return nil, errors.New("unexpected repo call")
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			L2TTLSeconds:       60,
			NegativeTTLSeconds: 30,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)

	groupID := int64(9)
	cacheEntry := &domain.APIKeyAuthCacheEntry{
		Snapshot: &domain.APIKeyAuthSnapshot{
			Version:  apiKeyAuthSnapshotVersion,
			APIKeyID: 1,
			UserID:   2,
			GroupID:  &groupID,
			Status:   domain.StatusActive,
			User: domain.APIKeyAuthUserSnapshot{
				ID:          2,
				Status:      domain.StatusActive,
				Role:        domain.RoleUser,
				Balance:     10,
				Concurrency: 3,
			},
			Group: &domain.APIKeyAuthGroupSnapshot{
				ID:                  groupID,
				Name:                "g",
				Platform:            domain.PlatformAnthropic,
				Status:              domain.StatusActive,
				SubscriptionType:    domain.SubscriptionTypeStandard,
				RateMultiplier:      1,
				ModelRoutingEnabled: true,
				ModelRouting: map[string][]int64{
					"claude-opus-*": {1, 2},
				},
			},
		},
	}
	cache.getAuthCache = func(ctx context.Context, key string) (*domain.APIKeyAuthCacheEntry, error) {
		return cacheEntry, nil
	}

	apiKey, err := svc.GetByKey(context.Background(), "k1")
	require.NoError(t, err)
	require.Equal(t, int64(1), apiKey.ID)
	require.Equal(t, int64(2), apiKey.User.ID)
	require.Equal(t, groupID, apiKey.Group.ID)
	require.True(t, apiKey.Group.ModelRoutingEnabled)
	require.Equal(t, map[string][]int64{"claude-opus-*": {1, 2}}, apiKey.Group.ModelRouting)
}

func TestAPIKeyService_SnapshotRoundTrip_PreservesMessagesDispatchModelConfig(t *testing.T) {
	svc := NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{})
	groupID := int64(9)
	apiKey := &domain.APIKey{
		ID:               1,
		UserID:           2,
		GroupID:          &groupID,
		Key:              "k-roundtrip",
		Name:             "Audit Key",
		Status:           domain.StatusActive,
		ConcurrencyLimit: 4,
		User: &domain.User{
			ID:          2,
			Status:      domain.StatusActive,
			Role:        domain.RoleUser,
			Balance:     10,
			Concurrency: 3,
		},
		Group: &domain.Group{
			ID:                    groupID,
			Name:                  "openai",
			Platform:              domain.PlatformOpenAI,
			Status:                domain.StatusActive,
			SubscriptionType:      domain.SubscriptionTypeStandard,
			RateMultiplier:        1,
			AllowMessagesDispatch: true,
			DefaultMappedModel:    "gpt-5.4",
			MessagesDispatchModelConfig: domain.OpenAIMessagesDispatchModelConfig{
				OpusMappedModel:   "gpt-5.4-nano",
				SonnetMappedModel: "gpt-5.3-codex",
				HaikuMappedModel:  "gpt-5.4-mini",
				ExactModelMappings: map[string]string{
					"claude-sonnet-4.5": "gpt-5.4-nano",
				},
			},
		},
	}

	snapshot := svc.SnapshotFromAPIKey(context.Background(), apiKey)
	roundTrip := svc.SnapshotToAPIKey(apiKey.Key, snapshot)

	require.NotNil(t, roundTrip)
	require.Equal(t, apiKey.Name, roundTrip.Name)
	require.Equal(t, apiKey.ConcurrencyLimit, roundTrip.ConcurrencyLimit)
	require.NotNil(t, roundTrip.Group)
	require.Equal(t, apiKey.Group.MessagesDispatchModelConfig, roundTrip.Group.MessagesDispatchModelConfig)
}

func TestAPIKeyService_SnapshotV22RoundTripCompilesGroupPricing(t *testing.T) {
	svc := NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{})
	groupID := int64(9)
	apiKey := &domain.APIKey{
		ID: 1, UserID: 2, GroupID: &groupID, Key: "k-pricing", Status: domain.StatusActive,
		User: &domain.User{ID: 2, Status: domain.StatusActive, Role: domain.RoleUser, Balance: 10, Concurrency: 1},
		Group: &domain.Group{
			ID: groupID, Name: "grok", Platform: domain.PlatformGrok, Status: domain.StatusActive,
			SubscriptionType: domain.SubscriptionTypeStandard, RateMultiplier: 1,
			LongContextPricingEnabled: false,
			ModelPricing:              []domain.ChannelModelPricing{testutil.TestGroupPricing(2e-6, 6e-6, "grok-*")},
		},
	}

	snapshot := svc.SnapshotFromAPIKey(context.Background(), apiKey)
	require.Equal(t, apiKeyAuthSnapshotVersion, snapshot.Version)
	roundTrip := svc.SnapshotToAPIKey(apiKey.Key, snapshot)
	require.NotNil(t, roundTrip.Group)
	require.False(t, roundTrip.Group.LongContextPricingEnabled)
	require.NotNil(t, roundTrip.Group.ModelPricingFor("grok-4.6"))
	require.NotSame(t, &apiKey.Group.ModelPricing[0], &roundTrip.Group.ModelPricing[0])
}

func TestAPIKeyService_GetByKeyRejectsV21Snapshot(t *testing.T) {
	cache := &authCacheStub{}
	var repoCalls int32
	repo := &authRepoStub{getByKeyForAuth: func(context.Context, string) (*domain.APIKey, error) {
		atomic.AddInt32(&repoCalls, 1)
		return &domain.APIKey{
			ID: 1, UserID: 2, Status: domain.StatusActive,
			User: &domain.User{ID: 2, Status: domain.StatusActive, Role: domain.RoleUser, Balance: 10, Concurrency: 1},
		}, nil
	}}
	cache.getAuthCache = func(context.Context, string) (*domain.APIKeyAuthCacheEntry, error) {
		return &domain.APIKeyAuthCacheEntry{Snapshot: &domain.APIKeyAuthSnapshot{Version: 21}}, nil
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, &config.Config{APIKeyAuth: config.APIKeyAuthCacheConfig{L2TTLSeconds: 60}})

	got, err := svc.GetByKey(context.Background(), "k-v21")
	require.NoError(t, err)
	require.Equal(t, int64(1), got.ID)
	require.Equal(t, int32(1), atomic.LoadInt32(&repoCalls))
}

func TestAPIKeyService_SnapshotRoundTrip_PreservesReasoningEffortPolicy(t *testing.T) {
	svc := NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{})
	groupID := int64(9)
	apiKey := &domain.APIKey{
		ID:      1,
		UserID:  2,
		GroupID: &groupID,
		Key:     "k-reasoning-policy",
		Status:  domain.StatusActive,
		User: &domain.User{
			ID:          2,
			Status:      domain.StatusActive,
			Role:        domain.RoleUser,
			Balance:     10,
			Concurrency: 3,
		},
		Group: &domain.Group{
			ID:                 groupID,
			Name:               "composite",
			Platform:           domain.PlatformComposite,
			Status:             domain.StatusActive,
			SubscriptionType:   domain.SubscriptionTypeStandard,
			RateMultiplier:     1,
			MaxReasoningEffort: "medium",
			ReasoningEffortMappings: []domain.ReasoningEffortMapping{
				{From: "max", To: "xhigh"},
			},
		},
	}

	snapshot := svc.SnapshotFromAPIKey(context.Background(), apiKey)
	roundTrip := svc.SnapshotToAPIKey(apiKey.Key, snapshot)

	require.NotNil(t, roundTrip)
	require.NotNil(t, roundTrip.Group)
	require.Equal(t, domain.PlatformComposite, roundTrip.Group.Platform)
	require.Equal(t, "medium", roundTrip.Group.MaxReasoningEffort)
	require.Equal(t, apiKey.Group.ReasoningEffortMappings, roundTrip.Group.ReasoningEffortMappings)
}

func TestAPIKeyService_GetByKey_IgnoresLegacyAuthCacheSnapshotWithoutMessagesDispatchConfig(t *testing.T) {
	cache := &authCacheStub{}
	var repoCalls int32
	repo := &authRepoStub{
		getByKeyForAuth: func(ctx context.Context, key string) (*domain.APIKey, error) {
			atomic.AddInt32(&repoCalls, 1)
			groupID := int64(9)
			return &domain.APIKey{
				ID:      1,
				UserID:  2,
				GroupID: &groupID,
				Status:  domain.StatusActive,
				User: &domain.User{
					ID:          2,
					Status:      domain.StatusActive,
					Role:        domain.RoleUser,
					Balance:     10,
					Concurrency: 3,
				},
				Group: &domain.Group{
					ID:                    groupID,
					Name:                  "openai",
					Platform:              domain.PlatformOpenAI,
					Status:                domain.StatusActive,
					Hydrated:              true,
					SubscriptionType:      domain.SubscriptionTypeStandard,
					RateMultiplier:        1,
					AllowMessagesDispatch: true,
					DefaultMappedModel:    "gpt-5.4",
					MessagesDispatchModelConfig: domain.OpenAIMessagesDispatchModelConfig{
						OpusMappedModel: "gpt-5.4-nano",
					},
				},
			}, nil
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			L2TTLSeconds: 60,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)

	groupID := int64(9)
	cache.getAuthCache = func(ctx context.Context, key string) (*domain.APIKeyAuthCacheEntry, error) {
		return &domain.APIKeyAuthCacheEntry{
			Snapshot: &domain.APIKeyAuthSnapshot{
				APIKeyID: 1,
				UserID:   2,
				GroupID:  &groupID,
				Status:   domain.StatusActive,
				User: domain.APIKeyAuthUserSnapshot{
					ID:          2,
					Status:      domain.StatusActive,
					Role:        domain.RoleUser,
					Balance:     10,
					Concurrency: 3,
				},
				Group: &domain.APIKeyAuthGroupSnapshot{
					ID:                    groupID,
					Name:                  "openai",
					Platform:              domain.PlatformOpenAI,
					Status:                domain.StatusActive,
					SubscriptionType:      domain.SubscriptionTypeStandard,
					RateMultiplier:        1,
					AllowMessagesDispatch: true,
					DefaultMappedModel:    "gpt-5.4",
				},
			},
		}, nil
	}

	apiKey, err := svc.GetByKey(context.Background(), "k-legacy")
	require.NoError(t, err)
	require.Equal(t, int32(1), atomic.LoadInt32(&repoCalls))
	require.NotNil(t, apiKey.Group)
	require.Equal(t, "gpt-5.4-nano", apiKey.Group.MessagesDispatchModelConfig.OpusMappedModel)
}

func TestAPIKeyService_GetByKey_NegativeCache(t *testing.T) {
	cache := &authCacheStub{}
	repo := &authRepoStub{
		getByKeyForAuth: func(ctx context.Context, key string) (*domain.APIKey, error) {
			return nil, errors.New("unexpected repo call")
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			L2TTLSeconds:       60,
			NegativeTTLSeconds: 30,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)
	cache.getAuthCache = func(ctx context.Context, key string) (*domain.APIKeyAuthCacheEntry, error) {
		return &domain.APIKeyAuthCacheEntry{NotFound: true}, nil
	}

	_, err := svc.GetByKey(context.Background(), "missing")
	require.ErrorIs(t, err, domain.ErrAPIKeyNotFound)
}

func TestAPIKeyService_GetByKey_CacheMissStoresL2(t *testing.T) {
	cache := &authCacheStub{}
	repo := &authRepoStub{
		getByKeyForAuth: func(ctx context.Context, key string) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:     5,
				UserID: 7,
				Status: domain.StatusActive,
				User: &domain.User{
					ID:          7,
					Status:      domain.StatusActive,
					Role:        domain.RoleUser,
					Balance:     12,
					Concurrency: 2,
				},
			}, nil
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			L2TTLSeconds:       60,
			NegativeTTLSeconds: 30,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)
	cache.getAuthCache = func(ctx context.Context, key string) (*domain.APIKeyAuthCacheEntry, error) {
		return nil, errAuthCacheMiss
	}

	apiKey, err := svc.GetByKey(context.Background(), "k2")
	require.NoError(t, err)
	require.Equal(t, int64(5), apiKey.ID)
	require.Len(t, cache.setAuthKeys, 1)
}

func TestAPIKeyService_GetByKey_UsesL1Cache(t *testing.T) {
	var calls int32
	cache := &authCacheStub{}
	repo := &authRepoStub{
		getByKeyForAuth: func(ctx context.Context, key string) (*domain.APIKey, error) {
			atomic.AddInt32(&calls, 1)
			return &domain.APIKey{
				ID:     21,
				UserID: 3,
				Status: domain.StatusActive,
				User: &domain.User{
					ID:          3,
					Status:      domain.StatusActive,
					Role:        domain.RoleUser,
					Balance:     5,
					Concurrency: 2,
				},
			}, nil
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			L1Size:       1000,
			L1TTLSeconds: 60,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)
	require.NotNil(t, svc.authCacheL1)

	_, err := svc.GetByKey(context.Background(), "k-l1")
	require.NoError(t, err)
	svc.authCacheL1.Wait()
	cacheKey := svc.authCacheKey("k-l1")
	_, ok := svc.authCacheL1.Get(cacheKey)
	require.True(t, ok)
	_, err = svc.GetByKey(context.Background(), "k-l1")
	require.NoError(t, err)
	require.Equal(t, int32(1), atomic.LoadInt32(&calls))
}

func TestAPIKeyService_InvalidateAuthCacheByUserID(t *testing.T) {
	cache := &authCacheStub{}
	repo := &authRepoStub{
		listKeysByUserID: func(ctx context.Context, userID int64) ([]string, error) {
			return []string{"k1", "k2"}, nil
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			L1Size:             100,
			L1TTLSeconds:       60,
			L2TTLSeconds:       60,
			NegativeTTLSeconds: 30,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)
	cacheKey := svc.authCacheKey("k1")
	svc.setAuthCacheL1(cacheKey, &domain.APIKeyAuthCacheEntry{Snapshot: &domain.APIKeyAuthSnapshot{Version: apiKeyAuthSnapshotVersion}})
	svc.authCacheL1.Wait()
	_, cached := svc.authCacheL1.Get(cacheKey)
	require.True(t, cached)

	svc.InvalidateAuthCacheByUserID(context.Background(), 7)
	svc.authCacheL1.Wait()
	require.Len(t, cache.deleteAuthKeys, 2)
	require.Len(t, cache.publishedAuthKeys, 2)
	_, cached = svc.authCacheL1.Get(cacheKey)
	require.False(t, cached)
}

func TestAPIKeyService_InvalidateAuthCacheByGroupID(t *testing.T) {
	cache := &authCacheStub{}
	repo := &authRepoStub{
		listKeysByGroupID: func(ctx context.Context, groupID int64) ([]string, error) {
			return []string{"k1", "k2"}, nil
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			L2TTLSeconds: 60,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)

	svc.InvalidateAuthCacheByGroupID(context.Background(), 9)
	require.Len(t, cache.deleteAuthKeys, 2)
}

func TestAPIKeyService_InvalidateAuthCacheByKey(t *testing.T) {
	cache := &authCacheStub{}
	repo := &authRepoStub{
		listKeysByUserID: func(ctx context.Context, userID int64) ([]string, error) {
			return nil, nil
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			L2TTLSeconds: 60,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)

	svc.InvalidateAuthCacheByKey(context.Background(), "k1")
	require.Len(t, cache.deleteAuthKeys, 1)
}

func TestAPIKeyService_GetByKey_CachesNegativeOnRepoMiss(t *testing.T) {
	var repoCalls atomic.Int32
	cache := &authCacheStub{}
	repo := &authRepoStub{
		getByKeyForAuth: func(ctx context.Context, key string) (*domain.APIKey, error) {
			repoCalls.Add(1)
			return nil, domain.ErrAPIKeyNotFound
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			L1Size:             100,
			L1TTLSeconds:       60,
			L2TTLSeconds:       60,
			NegativeTTLSeconds: 30,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)
	cache.getAuthCache = func(ctx context.Context, key string) (*domain.APIKeyAuthCacheEntry, error) {
		return nil, errAuthCacheMiss
	}

	_, err := svc.GetByKey(context.Background(), "missing")
	require.ErrorIs(t, err, domain.ErrAPIKeyNotFound)
	require.Empty(t, cache.setAuthKeys, "attacker-controlled misses must not be written to Redis")
	svc.authNegativeCacheL1.Wait()
	_, err = svc.GetByKey(context.Background(), "missing")
	require.ErrorIs(t, err, domain.ErrAPIKeyNotFound)
	require.Equal(t, int32(1), repoCalls.Load())
}

func TestAPIKeyService_GetByKeyRejectsInvalidLengthBeforeCaches(t *testing.T) {
	var cacheCalls atomic.Int32
	cache := &authCacheStub{getAuthCache: func(context.Context, string) (*domain.APIKeyAuthCacheEntry, error) {
		cacheCalls.Add(1)
		return nil, errAuthCacheMiss
	}}
	repo := &authRepoStub{getByKeyForAuth: func(context.Context, string) (*domain.APIKey, error) {
		t.Fatal("invalid credential reached repository")
		return nil, nil
	}}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, &config.Config{APIKeyAuth: config.APIKeyAuthCacheConfig{L2TTLSeconds: 60}})

	for _, key := range []string{"", strings.Repeat("x", MaxAPIKeyCredentialBytes+1)} {
		_, err := svc.GetByKey(context.Background(), key)
		require.ErrorIs(t, err, domain.ErrAPIKeyNotFound)
	}
	require.Zero(t, cacheCalls.Load())
}

func TestAPIKeyService_GetByKeyAllowsMaximumLength(t *testing.T) {
	key := strings.Repeat("x", MaxAPIKeyCredentialBytes)
	var repoCalls atomic.Int32
	repo := &authRepoStub{getByKeyForAuth: func(_ context.Context, got string) (*domain.APIKey, error) {
		repoCalls.Add(1)
		require.Equal(t, key, got)
		return nil, domain.ErrAPIKeyNotFound
	}}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, nil, &config.Config{})
	_, err := svc.GetByKey(context.Background(), key)
	require.ErrorIs(t, err, domain.ErrAPIKeyNotFound)
	require.Equal(t, int32(1), repoCalls.Load())
}

func TestAPIKeyService_GetByKeyRejectsNonUTF8BeforeLookup(t *testing.T) {
	repo := &authRepoStub{getByKeyForAuth: func(context.Context, string) (*domain.APIKey, error) {
		t.Fatal("non-UTF-8 credential reached repository")
		return nil, nil
	}}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, nil, &config.Config{})
	_, err := svc.GetByKey(context.Background(), "sk-\xff\xfe")
	require.ErrorIs(t, err, domain.ErrAPIKeyNotFound)
}

func TestAPIKeyService_AuthLookupBulkheadRejectsExcessMisses(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	repo := &authRepoStub{getByKeyForAuth: func(context.Context, string) (*domain.APIKey, error) {
		close(entered)
		<-release
		return nil, domain.ErrAPIKeyNotFound
	}}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, nil, &config.Config{APIKeyAuth: config.APIKeyAuthCacheConfig{LookupConcurrency: 1}})

	done := make(chan error, 1)
	go func() {
		_, err := svc.GetByKey(context.Background(), "first")
		done <- err
	}()
	<-entered

	_, err := svc.GetByKey(context.Background(), "second")
	require.ErrorIs(t, err, domain.ErrAPIKeyAuthOverloaded)
	metrics := svc.AuthLookupMetrics()
	require.Equal(t, uint64(2), metrics.Total)
	require.Equal(t, uint64(1), metrics.Rejected)
	require.Equal(t, int64(1), metrics.InFlight)
	require.Equal(t, 1, metrics.Capacity)

	close(release)
	require.ErrorIs(t, <-done, domain.ErrAPIKeyNotFound)
}

func TestAPIKeyService_GetByKey_SingleflightCollapses(t *testing.T) {
	var calls int32
	cache := &authCacheStub{}
	repo := &authRepoStub{
		getByKeyForAuth: func(ctx context.Context, key string) (*domain.APIKey, error) {
			atomic.AddInt32(&calls, 1)
			time.Sleep(50 * time.Millisecond)
			return &domain.APIKey{
				ID:     11,
				UserID: 2,
				Status: domain.StatusActive,
				User: &domain.User{
					ID:          2,
					Status:      domain.StatusActive,
					Role:        domain.RoleUser,
					Balance:     1,
					Concurrency: 1,
				},
			}, nil
		},
	}
	cfg := &config.Config{
		APIKeyAuth: config.APIKeyAuthCacheConfig{
			Singleflight: true,
		},
	}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)

	start := make(chan struct{})
	wg := sync.WaitGroup{}
	errs := make([]error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			_, err := svc.GetByKey(context.Background(), "k1")
			errs[idx] = err
		}(i)
	}
	close(start)
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, int32(1), atomic.LoadInt32(&calls))
}

func TestAuthLateLookupCannotRefillAfterPriceChange(t *testing.T) {
	cache := &authCacheStub{}
	started, proceed := make(chan struct{}), make(chan struct{})
	var reads atomic.Int32
	repo := &authRepoStub{getByKeyForAuth: func(ctx context.Context, key string) (*domain.APIKey, error) {
		rate := reads.Add(1)
		if rate == 1 {
			close(started)
			<-proceed
		}
		id := int64(8)
		return &domain.APIKey{ID: 4, UserID: 7, User: &domain.User{ID: 7}, GroupID: &id, Group: &domain.Group{ID: id, RateMultiplier: float64(rate), Hydrated: true}}, nil
	}}
	cfg := &config.Config{APIKeyAuth: config.APIKeyAuthCacheConfig{L1Size: 256, L1TTLSeconds: 60, L2TTLSeconds: 60, Singleflight: true}}
	svc := NewAPIKeyService(repo, nil, nil, nil, nil, cache, cfg)
	defer svc.authCacheL1.Close()
	old := make(chan *domain.APIKey, 1)
	go func() { k, _ := svc.GetByKey(t.Context(), "rate-change"); old <- k }()
	<-started
	svc.InvalidateAuthCacheByKey(t.Context(), "rate-change")
	next, err := svc.GetByKey(t.Context(), "rate-change")
	close(proceed)
	require.NoError(t, err)
	require.Equal(t, 2., next.Group.RateMultiplier)
	previous := <-old
	require.NotNil(t, previous)
	require.Equal(t, 1., previous.Group.RateMultiplier)
	require.Len(t, cache.setAuthKeys, 1)
	latest, err := svc.GetByKey(t.Context(), "rate-change")
	require.NoError(t, err)
	require.Equal(t, 2., latest.Group.RateMultiplier)
	require.EqualValues(t, 2, reads.Load())
}
