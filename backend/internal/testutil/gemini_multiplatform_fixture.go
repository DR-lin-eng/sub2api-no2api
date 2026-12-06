package testutil

import (
	"context"
	"errors"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

// mockAccountRepoForGemini Gemini 测试用的 mock
type MockAccountRepoForGemini struct {
	Accounts           []domain.Account                                                                       `json:"-" yaml:"-"`
	AccountsByID       map[int64]*domain.Account                                                              `json:"-" yaml:"-"`
	ListByGroupFunc    func(ctx context.Context, groupID int64, platforms []string) ([]domain.Account, error) `json:"-" yaml:"-"`
	ListByPlatformFunc func(ctx context.Context, platforms []string) ([]domain.Account, error)                `json:"-" yaml:"-"`
}

func (m *MockAccountRepoForGemini) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	if acc, ok := m.AccountsByID[id]; ok {
		return acc, nil
	}
	return nil, errors.New("account not found")
}

func (m *MockAccountRepoForGemini) GetByIDs(ctx context.Context, ids []int64) ([]*domain.Account, error) {
	var result []*domain.Account
	for _, id := range ids {
		if acc, ok := m.AccountsByID[id]; ok {
			result = append(result, acc)
		}
	}
	return result, nil
}

func (m *MockAccountRepoForGemini) ExistsByID(ctx context.Context, id int64) (bool, error) {
	if m.AccountsByID == nil {
		return false, nil
	}
	_, ok := m.AccountsByID[id]
	return ok, nil
}

func (m *MockAccountRepoForGemini) ListSchedulableByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	var result []domain.Account
	for _, acc := range m.Accounts {
		if acc.Platform == platform && acc.IsSchedulable() {
			result = append(result, acc)
		}
	}
	return result, nil
}

func (m *MockAccountRepoForGemini) ListSchedulableByGroupIDAndPlatform(ctx context.Context, groupID int64, platform string) ([]domain.Account, error) {
	// 测试时不区分 groupID，直接按 platform 过滤
	return m.ListSchedulableByPlatform(ctx, platform)
}

// Stub methods to implement AccountRepository interface
func (m *MockAccountRepoForGemini) Create(ctx context.Context, account *domain.Account) error {
	return nil
}

func (m *MockAccountRepoForGemini) GetByCRSAccountID(ctx context.Context, crsAccountID string) (*domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForGemini) FindByExtraField(ctx context.Context, key string, value any) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForGemini) ListCRSAccountIDs(ctx context.Context) (map[string]int64, error) {
	return nil, nil
}

func (m *MockAccountRepoForGemini) Update(ctx context.Context, account *domain.Account) error {
	return nil
}

func (m *MockAccountRepoForGemini) Delete(ctx context.Context, id int64) error { return nil }

func (m *MockAccountRepoForGemini) List(ctx context.Context, params pagination.PaginationParams) ([]domain.Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (m *MockAccountRepoForGemini) ListWithFilters(ctx context.Context, params pagination.PaginationParams, platform, accountType, status, search string, groupID int64, privacyMode string) ([]domain.Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (m *MockAccountRepoForGemini) ListAllWithFilters(ctx context.Context, platform, accountType, status, search string, groupID int64, privacyMode string) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForGemini) ListByGroup(ctx context.Context, groupID int64) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForGemini) ListActive(ctx context.Context) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForGemini) ListByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForGemini) UpdateLastUsed(ctx context.Context, id int64) error { return nil }

func (m *MockAccountRepoForGemini) BatchUpdateLastUsed(ctx context.Context, updates map[int64]time.Time) error {
	return nil
}

func (m *MockAccountRepoForGemini) SetError(ctx context.Context, id int64, errorMsg string) error {
	return nil
}

func (m *MockAccountRepoForGemini) ClearError(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForGemini) SetSchedulable(ctx context.Context, id int64, schedulable bool) error {
	return nil
}

func (m *MockAccountRepoForGemini) AutoPauseExpiredAccounts(ctx context.Context, now time.Time) (int64, error) {
	return 0, nil
}

func (m *MockAccountRepoForGemini) BindGroups(ctx context.Context, accountID int64, groupIDs []int64) error {
	return nil
}

func (m *MockAccountRepoForGemini) ListSchedulable(ctx context.Context) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForGemini) ListSchedulableByGroupID(ctx context.Context, groupID int64) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForGemini) ListSchedulableByPlatforms(ctx context.Context, platforms []string) ([]domain.Account, error) {
	if m.ListByPlatformFunc != nil {
		return m.ListByPlatformFunc(ctx, platforms)
	}
	var result []domain.Account
	platformSet := make(map[string]bool)
	for _, p := range platforms {
		platformSet[p] = true
	}
	for _, acc := range m.Accounts {
		if platformSet[acc.Platform] && acc.IsSchedulable() {
			result = append(result, acc)
		}
	}
	return result, nil
}

func (m *MockAccountRepoForGemini) ListSchedulableByGroupIDAndPlatforms(ctx context.Context, groupID int64, platforms []string) ([]domain.Account, error) {
	if m.ListByGroupFunc != nil {
		return m.ListByGroupFunc(ctx, groupID, platforms)
	}
	return m.ListSchedulableByPlatforms(ctx, platforms)
}

func (m *MockAccountRepoForGemini) ListSchedulableUngroupedByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	return m.ListSchedulableByPlatform(ctx, platform)
}

func (m *MockAccountRepoForGemini) ListSchedulableUngroupedByPlatforms(ctx context.Context, platforms []string) ([]domain.Account, error) {
	return m.ListSchedulableByPlatforms(ctx, platforms)
}

func (m *MockAccountRepoForGemini) ListModelAvailabilityCandidates(ctx context.Context, _ *int64, platforms []string, _ bool) ([]domain.Account, error) {
	return m.ListSchedulableByPlatforms(ctx, platforms)
}

func (m *MockAccountRepoForGemini) SetRateLimited(ctx context.Context, id int64, resetAt time.Time) error {
	return nil
}

func (m *MockAccountRepoForGemini) SetModelRateLimit(ctx context.Context, id int64, scope string, resetAt time.Time, reason ...string) error {
	return nil
}

func (m *MockAccountRepoForGemini) SetOverloaded(ctx context.Context, id int64, until time.Time) error {
	return nil
}

func (m *MockAccountRepoForGemini) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	return nil
}

func (m *MockAccountRepoForGemini) ClearTempUnschedulable(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForGemini) ClearRateLimit(ctx context.Context, id int64) error { return nil }

func (m *MockAccountRepoForGemini) ClearAntigravityQuotaScopes(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForGemini) ClearModelRateLimits(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForGemini) UpdateSessionWindow(ctx context.Context, id int64, start, end *time.Time, status string) error {
	return nil
}

func (m *MockAccountRepoForGemini) UpdateSessionWindowEnd(ctx context.Context, id int64, end time.Time) error {
	return nil
}

func (m *MockAccountRepoForGemini) UpdateExtra(ctx context.Context, id int64, updates map[string]any) error {
	return nil
}

func (m *MockAccountRepoForGemini) BulkUpdate(ctx context.Context, ids []int64, updates domain.AccountBulkUpdate) (int64, error) {
	return 0, nil
}

func (m *MockAccountRepoForGemini) IncrementQuotaUsed(ctx context.Context, id int64, amount float64) error {
	return nil
}

func (m *MockAccountRepoForGemini) ResetQuotaUsed(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForGemini) RevertProxyFallback(ctx context.Context, accountID int64) error {
	return nil
}

func (m *MockAccountRepoForGemini) ListShadowsByParent(ctx context.Context, parentID int64) ([]*domain.Account, error) {
	return nil, nil
}
