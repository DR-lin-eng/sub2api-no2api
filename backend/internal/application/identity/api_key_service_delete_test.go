//go:build unit

// API Key 服务删除方法的单元测试
// 测试 APIKeyService.Delete 方法在各种场景下的行为，
// 包括权限验证、缓存清理和错误处理

package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

// apiKeyCacheStub 是 APIKeyCache 接口的测试桩实现。
// 用于验证删除操作时缓存清理逻辑是否被正确调用。
//
// 设计说明：
//   - createCounts: 记录调用 IncrementCreateCount 时传入的用户 ID
type apiKeyCacheStub struct {
	createCounts   []int64  // 记录调用 IncrementCreateCount 时传入的用户 ID
	deleteAuthKeys []string // 记录调用 DeleteAuthCache 时传入的缓存 key
}

// GetCreateAttemptCount 返回 0，表示用户未超过创建次数限制
func (s *apiKeyCacheStub) GetCreateAttemptCount(ctx context.Context, userID int64) (int, error) {
	return 0, nil
}

// IncrementCreateAttemptCount 空实现，本测试不验证此行为
func (s *apiKeyCacheStub) IncrementCreateAttemptCount(ctx context.Context, userID int64) error {
	return nil
}

// IncrementCreateCount 记录用户 ID，删除 Key 不应触发创建计数。
func (s *apiKeyCacheStub) IncrementCreateCount(ctx context.Context, userID int64, window time.Duration) (int64, error) {
	s.createCounts = append(s.createCounts, userID)
	return int64(len(s.createCounts)), nil
}

// IncrementDailyUsage 空实现，本测试不验证此行为
func (s *apiKeyCacheStub) IncrementDailyUsage(ctx context.Context, apiKey string) error {
	return nil
}

// SetDailyUsageExpiry 空实现，本测试不验证此行为
func (s *apiKeyCacheStub) SetDailyUsageExpiry(ctx context.Context, apiKey string, ttl time.Duration) error {
	return nil
}

func (s *apiKeyCacheStub) GetAuthCache(ctx context.Context, key string) (*domain.APIKeyAuthCacheEntry, error) {
	return nil, nil
}

func (s *apiKeyCacheStub) SetAuthCache(ctx context.Context, key string, entry *domain.APIKeyAuthCacheEntry, ttl time.Duration) error {
	return nil
}

func (s *apiKeyCacheStub) DeleteAuthCache(ctx context.Context, key string) error {
	s.deleteAuthKeys = append(s.deleteAuthKeys, key)
	return nil
}

func (s *apiKeyCacheStub) PublishAuthCacheInvalidation(ctx context.Context, cacheKey string) error {
	return nil
}

func (s *apiKeyCacheStub) SubscribeAuthCacheInvalidation(ctx context.Context, handler func(cacheKey string)) error {
	return nil
}

// TestApiKeyService_Delete_OwnerMismatch 测试非所有者尝试删除时返回权限错误。
// 预期行为：
//   - GetKeyAndOwnerID 返回所有者 ID 为 1
//   - 调用者 userID 为 2（不匹配）
//   - 返回 ErrInsufficientPerms 错误
//   - Delete 方法不被调用
//   - 缓存不被清除
func TestApiKeyService_Delete_OwnerMismatch(t *testing.T) {
	repo := &testutil.ApiKeyRepoStub{
		ApiKey: &domain.APIKey{ID: 10, UserID: 1, Key: "k"},
	}
	cache := &apiKeyCacheStub{}
	svc := &APIKeyService{apiKeyRepo: repo, cache: cache}

	err := svc.Delete(context.Background(), 10, 2) // API Key ID=10, 调用者 userID=2
	require.ErrorIs(t, err, domain.ErrInsufficientPerms)
	require.Empty(t, repo.DeletedIDs)    // 验证删除操作未被调用
	require.Empty(t, cache.createCounts) // 验证缓存未被清除
	require.Empty(t, cache.deleteAuthKeys)
}

// TestApiKeyService_Delete_Success 测试所有者成功删除 API Key 的场景。
// 预期行为：
//   - GetKeyAndOwnerID 返回所有者 ID 为 7
//   - 调用者 userID 为 7（匹配）
//   - Delete 成功执行
//   - 缓存被正确清除（使用 ownerID）
//   - 返回 nil 错误
func TestApiKeyService_Delete_Success(t *testing.T) {
	repo := &testutil.ApiKeyRepoStub{
		ApiKey: &domain.APIKey{ID: 42, UserID: 7, Key: "k"},
	}
	cache := &apiKeyCacheStub{}
	svc := &APIKeyService{apiKeyRepo: repo, cache: cache}
	svc.lastUsedTouchL1.Store(int64(42), time.Now().Add(time.Minute))

	err := svc.Delete(context.Background(), 42, 7) // API Key ID=42, 调用者 userID=7
	require.NoError(t, err)
	require.Equal(t, []int64{42}, repo.DeletedIDs) // 验证正确的 API Key 被删除
	require.Empty(t, cache.createCounts)           // 删除不返还也不改变创建计数
	require.Equal(t, []string{svc.authCacheKey("k")}, cache.deleteAuthKeys)
	_, exists := svc.lastUsedTouchL1.Get(int64(42), time.Now())
	require.False(t, exists, "delete should clear touch debounce cache")
}

// TestApiKeyService_Delete_NotFound 测试删除不存在的 API Key 时返回正确的错误。
// 预期行为：
//   - GetKeyAndOwnerID 返回 ErrAPIKeyNotFound 错误
//   - 返回 ErrAPIKeyNotFound 错误（被 fmt.Errorf 包装）
//   - Delete 方法不被调用
//   - 缓存不被清除
func TestApiKeyService_Delete_NotFound(t *testing.T) {
	repo := &testutil.ApiKeyRepoStub{GetByIDErr: domain.ErrAPIKeyNotFound}
	cache := &apiKeyCacheStub{}
	svc := &APIKeyService{apiKeyRepo: repo, cache: cache}

	err := svc.Delete(context.Background(), 99, 1)
	require.ErrorIs(t, err, domain.ErrAPIKeyNotFound)
	require.Empty(t, repo.DeletedIDs)
	require.Empty(t, cache.createCounts)
	require.Empty(t, cache.deleteAuthKeys)
}

func TestAPIKeyService_List_FillsCurrentConcurrency(t *testing.T) {
	repo := &testutil.ApiKeyRepoStub{
		AllowListByUserID: true,
		ListByUserIDKeys: []domain.APIKey{
			{ID: 10, UserID: 7, Key: "sk-10", Name: "key-10"},
			{ID: 11, UserID: 7, Key: "sk-11", Name: "key-11"},
		},
	}
	concurrency := scheduler.NewConcurrencyService(&testutil.StubConcurrencyCacheForTest{
		ApiKeyConcurrency: map[int64]int{10: 2, 11: 0},
	})
	svc := &APIKeyService{apiKeyRepo: repo, concurrencyService: concurrency}

	keys, _, err := svc.List(context.Background(), 7, pagination.PaginationParams{Page: 1, PageSize: 20}, domain.APIKeyListFilters{})
	require.NoError(t, err)
	require.Len(t, keys, 2)
	require.Equal(t, 2, keys[0].CurrentConcurrency)
	require.Equal(t, 0, keys[1].CurrentConcurrency)
}

func TestAPIKeyService_List_SortByCurrentConcurrency(t *testing.T) {
	groupID := int64(42)
	keys := []domain.APIKey{
		{ID: 1, UserID: 7, Key: "sk-target-1", Name: "target-one", GroupID: &groupID, Status: domain.StatusActive},
		{ID: 2, UserID: 7, Key: "sk-target-2", Name: "target-two", GroupID: &groupID, Status: domain.StatusActive},
		{ID: 3, UserID: 7, Key: "sk-target-3", Name: "target-three", GroupID: &groupID, Status: domain.StatusActive},
		{ID: 4, UserID: 7, Key: "sk-target-4", Name: "target-four", GroupID: &groupID, Status: domain.StatusActive},
		{ID: 9, UserID: 7, Key: "sk-target-9", Name: "target-inactive", GroupID: &groupID, Status: domain.StatusDisabled},
		{ID: 10, UserID: 7, Key: "sk-other-10", Name: "other", GroupID: &groupID, Status: domain.StatusActive},
		{ID: 11, UserID: 7, Key: "sk-target-11", Name: "target-no-group", Status: domain.StatusActive},
		{ID: 12, UserID: 8, Key: "sk-target-12", Name: "target-other-user", GroupID: &groupID, Status: domain.StatusActive},
	}
	filters := domain.APIKeyListFilters{
		Search:  "target",
		Status:  domain.StatusActive,
		GroupID: &groupID,
	}
	repo := &testutil.ApiKeyRepoStub{
		AllowListAllByUserID: true,
		ListAllByUserIDKeys:  keys,
	}
	concurrency := scheduler.NewConcurrencyService(&testutil.StubConcurrencyCacheForTest{
		ApiKeyConcurrency: map[int64]int{
			1:  5,
			2:  5,
			3:  2,
			4:  8,
			9:  99,
			10: 99,
			11: 99,
			12: 99,
		},
	})
	svc := &APIKeyService{apiKeyRepo: repo, concurrencyService: concurrency}

	got, page, err := svc.List(context.Background(), 7, pagination.PaginationParams{
		Page:      2,
		PageSize:  2,
		SortBy:    "current_concurrency",
		SortOrder: "desc",
	}, filters)
	require.NoError(t, err)
	require.Equal(t, []int64{1, 3}, apiKeyTestIDs(got))
	require.Equal(t, int64(4), page.Total)
	require.Equal(t, 2, page.Page)
	require.Equal(t, 2, page.PageSize)
	require.Equal(t, 2, page.Pages)
	require.Empty(t, repo.ListByUserIDCalls)
	require.Equal(t, []int64{7}, repo.ListAllByUserIDCalls)
	require.Len(t, repo.ListAllByUserIDFilters, 1)
	require.Equal(t, filters.Search, repo.ListAllByUserIDFilters[0].Search)
	require.Equal(t, filters.Status, repo.ListAllByUserIDFilters[0].Status)
	require.NotNil(t, repo.ListAllByUserIDFilters[0].GroupID)
	require.Equal(t, groupID, *repo.ListAllByUserIDFilters[0].GroupID)
}

func TestAPIKeyService_List_SortByCurrentConcurrencyAscTiesByID(t *testing.T) {
	repo := &testutil.ApiKeyRepoStub{
		AllowListAllByUserID: true,
		ListAllByUserIDKeys: []domain.APIKey{
			{ID: 1, UserID: 7, Key: "sk-1", Name: "one", Status: domain.StatusActive},
			{ID: 2, UserID: 7, Key: "sk-2", Name: "two", Status: domain.StatusActive},
			{ID: 3, UserID: 7, Key: "sk-3", Name: "three", Status: domain.StatusActive},
			{ID: 4, UserID: 7, Key: "sk-4", Name: "four", Status: domain.StatusActive},
		},
	}
	concurrency := scheduler.NewConcurrencyService(&testutil.StubConcurrencyCacheForTest{
		ApiKeyConcurrency: map[int64]int{1: 5, 2: 5, 3: 2, 4: 8},
	})
	svc := &APIKeyService{apiKeyRepo: repo, concurrencyService: concurrency}

	got, page, err := svc.List(context.Background(), 7, pagination.PaginationParams{
		Page:      1,
		PageSize:  4,
		SortBy:    "current_concurrency",
		SortOrder: "asc",
	}, domain.APIKeyListFilters{})
	require.NoError(t, err)
	require.Equal(t, []int64{3, 1, 2, 4}, apiKeyTestIDs(got))
	require.Equal(t, 4, page.PageSize)
}

func apiKeyTestIDs(keys []domain.APIKey) []int64 {
	ids := make([]int64, 0, len(keys))
	for _, key := range keys {
		ids = append(ids, key.ID)
	}
	return ids
}

func TestAPIKeyService_GetByID_FillsCurrentConcurrency(t *testing.T) {
	repo := &testutil.ApiKeyRepoStub{
		ApiKey: &domain.APIKey{ID: 10, UserID: 7, Key: "sk-10", Name: "key-10"},
	}
	concurrency := scheduler.NewConcurrencyService(&testutil.StubConcurrencyCacheForTest{
		ApiKeyConcurrency: map[int64]int{10: 4},
	})
	svc := &APIKeyService{apiKeyRepo: repo, concurrencyService: concurrency}

	key, err := svc.GetByID(context.Background(), 10)
	require.NoError(t, err)
	require.Equal(t, 4, key.CurrentConcurrency)
}

// TestApiKeyService_Delete_DeleteFails 测试删除操作失败时的错误处理。
// 预期行为：
//   - GetKeyAndOwnerID 返回正确的所有者 ID
//   - 所有权验证通过
//   - DeleteWithAudit 被调用但返回错误
//   - 删除失败时缓存不被清除（缓存清理在删除成功后执行，消除竞态）
//   - 返回包含 "delete api key" 的错误信息
func TestApiKeyService_Delete_DeleteFails(t *testing.T) {
	repo := &testutil.ApiKeyRepoStub{
		ApiKey:    &domain.APIKey{ID: 42, UserID: 3, Key: "k"},
		DeleteErr: errors.New("delete failed"),
	}
	cache := &apiKeyCacheStub{}
	svc := &APIKeyService{apiKeyRepo: repo, cache: cache}

	err := svc.Delete(context.Background(), 3, 3) // API Key ID=3, 调用者 userID=3
	require.Error(t, err)
	require.ErrorContains(t, err, "delete api key")
	require.Equal(t, []int64{3}, repo.DeletedIDs) // 验证 DeleteWithAudit 被调用
	require.Empty(t, cache.createCounts)          // 验证删除失败时缓存未被清除（新顺序：先删后清）
	require.Empty(t, cache.deleteAuthKeys)        // 验证删除失败时 auth 缓存未被清除
}
