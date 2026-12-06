//go:build unit

package gemini

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

// mockGroupRepoForGemini Gemini 测试用的 group repo mock
type mockGroupRepoForGemini struct {
	groups           map[int64]*domain.Group
	getByIDCalls     int
	getByIDLiteCalls int
}

func (m *mockGroupRepoForGemini) GetByID(ctx context.Context, id int64) (*domain.Group, error) {
	m.getByIDCalls++
	if g, ok := m.groups[id]; ok {
		return g, nil
	}
	return nil, errors.New("group not found")
}

func (m *mockGroupRepoForGemini) GetByIDLite(ctx context.Context, id int64) (*domain.Group, error) {
	m.getByIDLiteCalls++
	if g, ok := m.groups[id]; ok {
		return g, nil
	}
	return nil, errors.New("group not found")
}

// Stub methods to implement GroupRepository interface
func (m *mockGroupRepoForGemini) Create(ctx context.Context, group *domain.Group) error { return nil }

func (m *mockGroupRepoForGemini) Update(ctx context.Context, group *domain.Group) error { return nil }

func (m *mockGroupRepoForGemini) Delete(ctx context.Context, id int64) error { return nil }

func (m *mockGroupRepoForGemini) DeleteCascade(ctx context.Context, id int64) ([]int64, error) {
	return nil, nil
}

func (m *mockGroupRepoForGemini) List(ctx context.Context, params pagination.PaginationParams) ([]domain.Group, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (m *mockGroupRepoForGemini) ListWithFilters(ctx context.Context, params pagination.PaginationParams, platform, status, search string, isExclusive *bool) ([]domain.Group, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (m *mockGroupRepoForGemini) ListActive(ctx context.Context) ([]domain.Group, error) {
	return nil, nil
}

func (m *mockGroupRepoForGemini) ListActiveByPlatform(ctx context.Context, platform string) ([]domain.Group, error) {
	return nil, nil
}

func (m *mockGroupRepoForGemini) ExistsByName(ctx context.Context, name string) (bool, error) {
	return false, nil
}

func (m *mockGroupRepoForGemini) GetAccountCount(ctx context.Context, groupID int64) (int64, int64, error) {
	return 0, 0, nil
}

func (m *mockGroupRepoForGemini) DeleteAccountGroupsByGroupID(ctx context.Context, groupID int64) (int64, error) {
	return 0, nil
}

func (m *mockGroupRepoForGemini) BindAccountsToGroup(ctx context.Context, groupID int64, accountIDs []int64) error {
	return nil
}

func (m *mockGroupRepoForGemini) GetAccountIDsByGroupIDs(ctx context.Context, groupIDs []int64) ([]int64, error) {
	return nil, nil
}

func (m *mockGroupRepoForGemini) UpdateSortOrders(ctx context.Context, updates []domain.GroupSortOrderUpdate) error {
	return nil
}

// mockGatewayCacheForGemini Gemini 测试用的 cache mock
type mockGatewayCacheForGemini struct {
	sessionBindings map[string]int64
	deletedSessions map[string]int
}

func (m *mockGatewayCacheForGemini) GetSessionAccountID(ctx context.Context, groupID int64, sessionHash string) (int64, error) {
	if id, ok := m.sessionBindings[sessionHash]; ok {
		return id, nil
	}
	return 0, errors.New("not found")
}

func (m *mockGatewayCacheForGemini) SetSessionAccountID(ctx context.Context, groupID int64, sessionHash string, accountID int64, ttl time.Duration) error {
	if m.sessionBindings == nil {
		m.sessionBindings = make(map[string]int64)
	}
	m.sessionBindings[sessionHash] = accountID
	return nil
}

func (m *mockGatewayCacheForGemini) RefreshSessionTTL(ctx context.Context, groupID int64, sessionHash string, ttl time.Duration) error {
	return nil
}

func (m *mockGatewayCacheForGemini) DeleteSessionAccountID(ctx context.Context, groupID int64, sessionHash string) error {
	if m.sessionBindings == nil {
		return nil
	}
	if m.deletedSessions == nil {
		m.deletedSessions = make(map[string]int)
	}
	m.deletedSessions[sessionHash]++
	delete(m.sessionBindings, sessionHash)
	return nil
}

// TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_GeminiPlatform 测试 Gemini 单平台选择
func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_GeminiPlatform(t *testing.T) {
	ctx := context.Background()

	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true},
			{ID: 2, Platform: domain.PlatformGemini, Priority: 2, Status: domain.StatusActive, Schedulable: true},
			{ID: 3, Platform: domain.PlatformAntigravity, Priority: 1, Status: domain.StatusActive, Schedulable: true}, // 应被隔离
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	// 无分组时使用 gemini 平台
	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "", "gemini-2.5-flash", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, int64(1), acc.ID, "应选择优先级最高的 gemini 账户")
	require.Equal(t, domain.PlatformGemini, acc.Platform, "无分组时应只返回 gemini 平台账户")
}

func TestGeminiMessagesCompatService_GroupResolution_ReusesContextGroup(t *testing.T) {
	ctx := context.Background()
	groupID := int64(7)
	group := &domain.Group{
		ID:       groupID,
		Platform: domain.PlatformGemini,
		Status:   domain.StatusActive,
		Hydrated: true,
	}
	ctx = context.WithValue(ctx, ctxkey.Group, group)

	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, &groupID, "", "gemini-2.5-flash", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, 0, groupRepo.getByIDCalls)
	require.Equal(t, 0, groupRepo.getByIDLiteCalls)
}

func TestGeminiMessagesCompatService_GroupResolution_UsesLiteFetch(t *testing.T) {
	ctx := context.Background()
	groupID := int64(7)

	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{
		groups: map[int64]*domain.Group{
			groupID: {ID: groupID, Platform: domain.PlatformGemini},
		},
	}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, &groupID, "", "gemini-2.5-flash", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, 0, groupRepo.getByIDCalls)
	require.Equal(t, 1, groupRepo.getByIDLiteCalls)
}

// TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_AntigravityGroup 测试 antigravity 分组
func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_AntigravityGroup(t *testing.T) {
	ctx := context.Background()

	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true},      // 应被隔离
			{ID: 2, Platform: domain.PlatformAntigravity, Priority: 1, Status: domain.StatusActive, Schedulable: true}, // 应被选择
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{
		groups: map[int64]*domain.Group{
			1: {ID: 1, Platform: domain.PlatformAntigravity},
		},
	}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	groupID := int64(1)
	acc, err := svc.SelectAccountForModelWithExclusions(ctx, &groupID, "", "gemini-2.5-flash", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, int64(2), acc.ID)
	require.Equal(t, domain.PlatformAntigravity, acc.Platform, "antigravity 分组应只返回 antigravity 账户")
}

// TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_OAuthPreferred 测试 OAuth 优先
func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_OAuthPreferred(t *testing.T) {
	ctx := context.Background()

	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Priority: 1, Status: domain.StatusActive, Schedulable: true, LastUsedAt: nil},
			{ID: 2, Platform: domain.PlatformGemini, Type: domain.AccountTypeOAuth, Priority: 1, Status: domain.StatusActive, Schedulable: true, LastUsedAt: nil},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "", "gemini-2.5-flash", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, int64(2), acc.ID, "同优先级且都未使用时，应优先选择 OAuth 账户")
	require.Equal(t, domain.AccountTypeOAuth, acc.Type)
}

// TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_NoAvailableAccounts 测试无可用账户
func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_NoAvailableAccounts(t *testing.T) {
	ctx := context.Background()

	repo := &testutil.MockAccountRepoForGemini{
		Accounts:     []domain.Account{},
		AccountsByID: map[int64]*domain.Account{},
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "", "gemini-2.5-flash", nil)
	require.Error(t, err)
	require.Nil(t, acc)
	require.Contains(t, err.Error(), "no available")
}

// TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_StickySession 测试粘性会话
func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_StickySession(t *testing.T) {
	ctx := context.Background()

	t.Run("粘性会话命中-同平台", func(t *testing.T) {
		repo := &testutil.MockAccountRepoForGemini{
			Accounts: []domain.Account{
				{ID: 1, Platform: domain.PlatformGemini, Priority: 2, Status: domain.StatusActive, Schedulable: true},
				{ID: 2, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true},
			},
			AccountsByID: map[int64]*domain.Account{},
		}
		for i := range repo.Accounts {
			repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
		}

		// 注意：缓存键使用 "gemini:" 前缀
		cache := &mockGatewayCacheForGemini{
			sessionBindings: map[string]int64{"gemini:session-123": 1},
		}
		groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

		svc := &GeminiMessagesCompatService{
			accountRepo: repo,
			groupRepo:   groupRepo,
			cache:       cache,
		}

		acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "session-123", "gemini-2.5-flash", nil)
		require.NoError(t, err)
		require.NotNil(t, acc)
		require.Equal(t, int64(1), acc.ID, "应返回粘性会话绑定的账户")
	})

	t.Run("粘性会话平台不匹配-降级选择", func(t *testing.T) {
		repo := &testutil.MockAccountRepoForGemini{
			Accounts: []domain.Account{
				{ID: 1, Platform: domain.PlatformAntigravity, Priority: 2, Status: domain.StatusActive, Schedulable: true}, // 粘性会话绑定
				{ID: 2, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true},
			},
			AccountsByID: map[int64]*domain.Account{},
		}
		for i := range repo.Accounts {
			repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
		}

		cache := &mockGatewayCacheForGemini{
			sessionBindings: map[string]int64{"gemini:session-123": 1}, // 绑定 antigravity 账户
		}
		groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

		svc := &GeminiMessagesCompatService{
			accountRepo: repo,
			groupRepo:   groupRepo,
			cache:       cache,
		}

		// 无分组时使用 gemini 平台，粘性会话绑定的 antigravity 账户平台不匹配
		acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "session-123", "gemini-2.5-flash", nil)
		require.NoError(t, err)
		require.NotNil(t, acc)
		require.Equal(t, int64(2), acc.ID, "粘性会话账户平台不匹配，应降级选择 gemini 账户")
		require.Equal(t, domain.PlatformGemini, acc.Platform)
	})

	t.Run("粘性会话不命中无前缀缓存键", func(t *testing.T) {
		repo := &testutil.MockAccountRepoForGemini{
			Accounts: []domain.Account{
				{ID: 1, Platform: domain.PlatformGemini, Priority: 2, Status: domain.StatusActive, Schedulable: true},
				{ID: 2, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true},
			},
			AccountsByID: map[int64]*domain.Account{},
		}
		for i := range repo.Accounts {
			repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
		}

		// 缓存键没有 "gemini:" 前缀，不应命中
		cache := &mockGatewayCacheForGemini{
			sessionBindings: map[string]int64{"session-123": 1},
		}
		groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

		svc := &GeminiMessagesCompatService{
			accountRepo: repo,
			groupRepo:   groupRepo,
			cache:       cache,
		}

		acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "session-123", "gemini-2.5-flash", nil)
		require.NoError(t, err)
		require.NotNil(t, acc)
		// 粘性会话未命中，按优先级选择
		require.Equal(t, int64(2), acc.ID, "粘性会话未命中，应按优先级选择")
	})

	t.Run("粘性会话不可调度-清理并回退选择", func(t *testing.T) {
		repo := &testutil.MockAccountRepoForGemini{
			Accounts: []domain.Account{
				{ID: 1, Platform: domain.PlatformGemini, Priority: 2, Status: domain.StatusDisabled, Schedulable: true},
				{ID: 2, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true},
			},
			AccountsByID: map[int64]*domain.Account{},
		}
		for i := range repo.Accounts {
			repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
		}

		cache := &mockGatewayCacheForGemini{
			sessionBindings: map[string]int64{"gemini:session-123": 1},
		}
		groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

		svc := &GeminiMessagesCompatService{
			accountRepo: repo,
			groupRepo:   groupRepo,
			cache:       cache,
		}

		acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "session-123", "gemini-2.5-flash", nil)
		require.NoError(t, err)
		require.NotNil(t, acc)
		require.Equal(t, int64(2), acc.ID)
		require.Equal(t, 1, cache.deletedSessions["gemini:session-123"])
		require.Equal(t, int64(2), cache.sessionBindings["gemini:session-123"])
	})
}

func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_ForcePlatformFallback(t *testing.T) {
	ctx := context.Background()
	groupID := int64(9)
	ctx = context.WithValue(ctx, ctxkey.ForcePlatform, domain.PlatformAntigravity)

	repo := &testutil.MockAccountRepoForGemini{
		ListByGroupFunc: func(ctx context.Context, groupID int64, platforms []string) ([]domain.Account, error) {
			return nil, nil
		},
		ListByPlatformFunc: func(ctx context.Context, platforms []string) ([]domain.Account, error) {
			return []domain.Account{
				{ID: 1, Platform: domain.PlatformAntigravity, Priority: 1, Status: domain.StatusActive, Schedulable: true},
			}, nil
		},
		AccountsByID: map[int64]*domain.Account{
			1: {ID: 1, Platform: domain.PlatformAntigravity, Priority: 1, Status: domain.StatusActive, Schedulable: true},
		},
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, &groupID, "", "gemini-2.5-flash", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, int64(1), acc.ID)

	svc.cfg = &config.Config{RunMode: config.RunModeSimple}
	svc.cfg.SimpleMode.GroupIsolation = true
	// The ungrouped account is also the pre-upgrade sticky account for this group.
	cache.sessionBindings = map[string]int64{"gemini:legacy": 1}
	acc, err = svc.SelectAccountForModelWithExclusions(ctx, &groupID, "legacy", "gemini-2.5-flash", nil)
	require.Error(t, err)
	require.Nil(t, acc)
	require.Equal(t, 1, cache.deletedSessions["gemini:legacy"])
}

func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_NoModelSupport(t *testing.T) {
	ctx := context.Background()

	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{
				ID:          1,
				Platform:    domain.PlatformGemini,
				Priority:    1,
				Status:      domain.StatusActive,
				Schedulable: true,
				Credentials: map[string]any{"model_mapping": map[string]any{"gemini-1.0-pro": "gemini-1.0-pro"}},
			},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "", "gemini-2.5-flash", nil)
	require.Error(t, err)
	require.Nil(t, acc)
	require.Contains(t, err.Error(), "supporting model")
}

func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_StickyMixedScheduling(t *testing.T) {
	ctx := context.Background()
	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformAntigravity, Priority: 1, Status: domain.StatusActive, Schedulable: true, Extra: map[string]any{"mixed_scheduling": true}},
			{ID: 2, Platform: domain.PlatformGemini, Priority: 2, Status: domain.StatusActive, Schedulable: true},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{
		sessionBindings: map[string]int64{"gemini:session-999": 1},
	}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "session-999", "gemini-2.5-flash", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, int64(1), acc.ID)
}

func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_SkipDisabledMixedScheduling(t *testing.T) {
	ctx := context.Background()
	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformAntigravity, Priority: 1, Status: domain.StatusActive, Schedulable: true},
			{ID: 2, Platform: domain.PlatformGemini, Priority: 2, Status: domain.StatusActive, Schedulable: true},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "", "gemini-2.5-flash", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, int64(2), acc.ID)
}

func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_ExcludedAccount(t *testing.T) {
	ctx := context.Background()
	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true},
			{ID: 2, Platform: domain.PlatformGemini, Priority: 2, Status: domain.StatusActive, Schedulable: true},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	excluded := map[int64]struct{}{1: {}}
	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "", "gemini-2.5-flash", excluded)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, int64(2), acc.ID)
}

func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_ListError(t *testing.T) {
	ctx := context.Background()
	repo := &testutil.MockAccountRepoForGemini{
		ListByPlatformFunc: func(ctx context.Context, platforms []string) ([]domain.Account, error) {
			return nil, errors.New("query failed")
		},
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "", "gemini-2.5-flash", nil)
	require.Error(t, err)
	require.Nil(t, acc)
	require.Contains(t, err.Error(), "query accounts failed")
}

func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_PreferOAuth(t *testing.T) {
	ctx := context.Background()
	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true, Type: domain.AccountTypeAPIKey},
			{ID: 2, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true, Type: domain.AccountTypeOAuth},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "", "gemini-2.5-pro", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, int64(2), acc.ID)
}

func TestGeminiMessagesCompatService_SelectAccountForModelWithExclusions_PreferLeastRecentlyUsed(t *testing.T) {
	ctx := context.Background()
	oldTime := time.Now().Add(-2 * time.Hour)
	newTime := time.Now().Add(-1 * time.Hour)
	repo := &testutil.MockAccountRepoForGemini{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true, LastUsedAt: &newTime},
			{ID: 2, Platform: domain.PlatformGemini, Priority: 1, Status: domain.StatusActive, Schedulable: true, LastUsedAt: &oldTime},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range repo.Accounts {
		repo.AccountsByID[repo.Accounts[i].ID] = &repo.Accounts[i]
	}

	cache := &mockGatewayCacheForGemini{}
	groupRepo := &mockGroupRepoForGemini{groups: map[int64]*domain.Group{}}

	svc := &GeminiMessagesCompatService{
		accountRepo: repo,
		groupRepo:   groupRepo,
		cache:       cache,
	}

	acc, err := svc.SelectAccountForModelWithExclusions(ctx, nil, "", "gemini-2.5-pro", nil)
	require.NoError(t, err)
	require.NotNil(t, acc)
	require.Equal(t, int64(2), acc.ID)
}

// TestGeminiPlatformRouting_DocumentRouteDecision 测试平台路由决策逻辑
func TestGeminiPlatformRouting_DocumentRouteDecision(t *testing.T) {
	tests := []struct {
		name            string
		platform        string
		expectedService string // "gemini" 表示 ForwardNative, "antigravity" 表示 ForwardGemini
	}{
		{
			name:            "Gemini平台走ForwardNative",
			platform:        domain.PlatformGemini,
			expectedService: "gemini",
		},
		{
			name:            "Antigravity平台走ForwardGemini",
			platform:        domain.PlatformAntigravity,
			expectedService: "antigravity",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := &domain.Account{Platform: tt.platform}

			// 模拟 Handler 层的路由逻辑
			var serviceName string
			if account.Platform == domain.PlatformAntigravity {
				serviceName = "antigravity"
			} else {
				serviceName = "gemini"
			}

			require.Equal(t, tt.expectedService, serviceName,
				"平台 %s 应该路由到 %s 服务", tt.platform, tt.expectedService)
		})
	}
}

func TestGeminiMessagesCompatService_isModelSupportedByAccount(t *testing.T) {
	svc := &GeminiMessagesCompatService{}

	tests := []struct {
		name     string
		account  *domain.Account
		model    string
		expected bool
	}{
		{
			name:     "Antigravity平台-支持gemini模型",
			account:  &domain.Account{Platform: domain.PlatformAntigravity},
			model:    "gemini-2.5-flash",
			expected: true,
		},
		{
			name:     "Antigravity平台-支持claude模型",
			account:  &domain.Account{Platform: domain.PlatformAntigravity},
			model:    "claude-sonnet-4-5",
			expected: true,
		},
		{
			name:     "Antigravity平台-不支持gpt模型",
			account:  &domain.Account{Platform: domain.PlatformAntigravity},
			model:    "gpt-4",
			expected: false,
		},
		{
			name:     "Antigravity平台-空模型允许",
			account:  &domain.Account{Platform: domain.PlatformAntigravity},
			model:    "",
			expected: true,
		},
		{
			name: "Antigravity平台-自定义映射-支持自定义模型",
			account: &domain.Account{
				Platform: domain.PlatformAntigravity,
				Credentials: map[string]any{
					"model_mapping": map[string]any{
						"my-custom-model": "upstream-model",
						"gpt-4o":          "some-model",
					},
				},
			},
			model:    "my-custom-model",
			expected: true,
		},
		{
			name: "Antigravity平台-自定义映射-不在映射中的模型不支持",
			account: &domain.Account{
				Platform: domain.PlatformAntigravity,
				Credentials: map[string]any{
					"model_mapping": map[string]any{
						"my-custom-model": "upstream-model",
					},
				},
			},
			model:    "claude-sonnet-4-5",
			expected: false,
		},
		{
			name:     "Gemini平台-无映射配置-支持所有模型",
			account:  &domain.Account{Platform: domain.PlatformGemini},
			model:    "gemini-2.5-flash",
			expected: true,
		},
		{
			name: "Gemini平台-有映射配置-只支持配置的模型",
			account: &domain.Account{
				Platform:    domain.PlatformGemini,
				Credentials: map[string]any{"model_mapping": map[string]any{"gemini-2.5-pro": "x"}},
			},
			model:    "gemini-2.5-flash",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.isModelSupportedByAccount(tt.account, tt.model)
			require.Equal(t, tt.expected, got)
		})
	}
}
