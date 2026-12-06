package testutil

import (
	"context"
	"errors"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

// mockAccountRepoForPlatform 单平台测试用的 mock
type MockAccountRepoForPlatform struct {
	Accounts         []domain.Account                                                     `json:"-" yaml:"-"`
	AccountsByID     map[int64]*domain.Account                                            `json:"-" yaml:"-"`
	ListPlatformFunc func(ctx context.Context, platform string) ([]domain.Account, error) `json:"-" yaml:"-"`
	GetByIDCalls     int                                                                  `json:"-" yaml:"-"`
}

func (m *MockAccountRepoForPlatform) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	m.GetByIDCalls++
	if acc, ok := m.AccountsByID[id]; ok {
		return acc, nil
	}
	return nil, errors.New("account not found")
}

func (m *MockAccountRepoForPlatform) GetByIDs(ctx context.Context, ids []int64) ([]*domain.Account, error) {
	var result []*domain.Account
	for _, id := range ids {
		if acc, ok := m.AccountsByID[id]; ok {
			result = append(result, acc)
		}
	}
	return result, nil
}

func (m *MockAccountRepoForPlatform) ExistsByID(ctx context.Context, id int64) (bool, error) {
	if m.AccountsByID == nil {
		return false, nil
	}
	_, ok := m.AccountsByID[id]
	return ok, nil
}

func (m *MockAccountRepoForPlatform) ListSchedulableByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	if m.ListPlatformFunc != nil {
		return m.ListPlatformFunc(ctx, platform)
	}
	var result []domain.Account
	for _, acc := range m.Accounts {
		if acc.Platform == platform && acc.IsSchedulable() {
			result = append(result, acc)
		}
	}
	return result, nil
}

func (m *MockAccountRepoForPlatform) ListSchedulableByGroupIDAndPlatform(ctx context.Context, groupID int64, platform string) ([]domain.Account, error) {
	return m.ListSchedulableByPlatform(ctx, platform)
}

// Stub methods to implement AccountRepository interface
func (m *MockAccountRepoForPlatform) Create(ctx context.Context, account *domain.Account) error {
	return nil
}

func (m *MockAccountRepoForPlatform) GetByCRSAccountID(ctx context.Context, crsAccountID string) (*domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForPlatform) FindByExtraField(ctx context.Context, key string, value any) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForPlatform) ListCRSAccountIDs(ctx context.Context) (map[string]int64, error) {
	return nil, nil
}

func (m *MockAccountRepoForPlatform) Update(ctx context.Context, account *domain.Account) error {
	return nil
}

func (m *MockAccountRepoForPlatform) Delete(ctx context.Context, id int64) error { return nil }

func (m *MockAccountRepoForPlatform) List(ctx context.Context, params pagination.PaginationParams) ([]domain.Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (m *MockAccountRepoForPlatform) ListWithFilters(ctx context.Context, params pagination.PaginationParams, platform, accountType, status, search string, groupID int64, privacyMode string) ([]domain.Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (m *MockAccountRepoForPlatform) ListAllWithFilters(ctx context.Context, platform, accountType, status, search string, groupID int64, privacyMode string) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForPlatform) ListByGroup(ctx context.Context, groupID int64) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForPlatform) ListActive(ctx context.Context) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForPlatform) ListByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	if m.ListPlatformFunc != nil {
		return m.ListPlatformFunc(ctx, platform)
	}
	var result []domain.Account
	for _, acc := range m.Accounts {
		if acc.Platform == platform && acc.Status == domain.StatusActive {
			result = append(result, acc)
		}
	}
	return result, nil
}

func (m *MockAccountRepoForPlatform) UpdateLastUsed(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) BatchUpdateLastUsed(ctx context.Context, updates map[int64]time.Time) error {
	return nil
}

func (m *MockAccountRepoForPlatform) SetError(ctx context.Context, id int64, errorMsg string) error {
	return nil
}

func (m *MockAccountRepoForPlatform) ClearError(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) SetSchedulable(ctx context.Context, id int64, schedulable bool) error {
	return nil
}

func (m *MockAccountRepoForPlatform) AutoPauseExpiredAccounts(ctx context.Context, now time.Time) (int64, error) {
	return 0, nil
}

func (m *MockAccountRepoForPlatform) BindGroups(ctx context.Context, accountID int64, groupIDs []int64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) ListSchedulable(ctx context.Context) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForPlatform) ListSchedulableByGroupID(ctx context.Context, groupID int64) ([]domain.Account, error) {
	return nil, nil
}

func (m *MockAccountRepoForPlatform) ListSchedulableByPlatforms(ctx context.Context, platforms []string) ([]domain.Account, error) {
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

func (m *MockAccountRepoForPlatform) ListSchedulableByGroupIDAndPlatforms(ctx context.Context, groupID int64, platforms []string) ([]domain.Account, error) {
	return m.ListSchedulableByPlatforms(ctx, platforms)
}

func (m *MockAccountRepoForPlatform) ListSchedulableUngroupedByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	return m.ListSchedulableByPlatform(ctx, platform)
}

func (m *MockAccountRepoForPlatform) ListSchedulableUngroupedByPlatforms(ctx context.Context, platforms []string) ([]domain.Account, error) {
	return m.ListSchedulableByPlatforms(ctx, platforms)
}

func (m *MockAccountRepoForPlatform) ListModelAvailabilityCandidates(ctx context.Context, groupID *int64, platforms []string, includeGrouped bool) ([]domain.Account, error) {
	if m.ListPlatformFunc != nil {
		return m.ListPlatformFunc(ctx, FirstPlatform(platforms))
	}
	platformSet := make(map[string]struct{}, len(platforms))
	for _, platform := range platforms {
		platformSet[platform] = struct{}{}
	}
	result := make([]domain.Account, 0, len(m.Accounts))
	for _, acc := range m.Accounts {
		if _, ok := platformSet[acc.Platform]; !ok || acc.Status != domain.StatusActive || !acc.Schedulable {
			continue
		}
		if groupID != nil {
			inGroup := false
			for _, accountGroup := range acc.AccountGroups {
				if accountGroup.GroupID == *groupID {
					inGroup = true
					break
				}
			}
			if !inGroup {
				for _, accountGroupID := range acc.GroupIDs {
					if accountGroupID == *groupID {
						inGroup = true
						break
					}
				}
			}
			if !inGroup {
				continue
			}
		} else if !includeGrouped && (len(acc.AccountGroups) > 0 || len(acc.GroupIDs) > 0) {
			continue
		}
		result = append(result, acc)
	}
	return result, nil
}

func (m *MockAccountRepoForPlatform) SetRateLimited(ctx context.Context, id int64, resetAt time.Time) error {
	return nil
}

func (m *MockAccountRepoForPlatform) SetModelRateLimit(ctx context.Context, id int64, scope string, resetAt time.Time, reason ...string) error {
	return nil
}

func (m *MockAccountRepoForPlatform) SetOverloaded(ctx context.Context, id int64, until time.Time) error {
	return nil
}

func (m *MockAccountRepoForPlatform) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	return nil
}

func (m *MockAccountRepoForPlatform) ClearTempUnschedulable(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) ClearRateLimit(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) ClearAntigravityQuotaScopes(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) ClearModelRateLimits(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) UpdateSessionWindow(ctx context.Context, id int64, start, end *time.Time, status string) error {
	return nil
}

func (m *MockAccountRepoForPlatform) UpdateSessionWindowEnd(ctx context.Context, id int64, end time.Time) error {
	return nil
}

func (m *MockAccountRepoForPlatform) UpdateExtra(ctx context.Context, id int64, updates map[string]any) error {
	return nil
}

func (m *MockAccountRepoForPlatform) BulkUpdate(ctx context.Context, ids []int64, updates domain.AccountBulkUpdate) (int64, error) {
	return 0, nil
}

func (m *MockAccountRepoForPlatform) IncrementQuotaUsed(ctx context.Context, id int64, amount float64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) ResetQuotaUsed(ctx context.Context, id int64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) RevertProxyFallback(ctx context.Context, accountID int64) error {
	return nil
}

func (m *MockAccountRepoForPlatform) ListShadowsByParent(ctx context.Context, parentID int64) ([]*domain.Account, error) {
	return nil, nil
}
