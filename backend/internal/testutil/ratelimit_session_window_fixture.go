package testutil

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

// sessionWindowMockRepo is a minimal AccountRepository mock that records calls
// made by UpdateSessionWindow. Unrelated methods panic if invoked.
type SessionWindowMockRepo struct {
	// captured calls
	SessionWindowCalls []swCall `json:"-" yaml:"-"`
	UpdateExtraCalls   []UeCall `json:"-" yaml:"-"`
	ClearRateLimitIDs  []int64  `json:"-" yaml:"-"`
}

type swCall struct {
	ID     int64
	Start  *time.Time
	End    *time.Time
	Status string
}

type UeCall struct {
	ID      int64
	Updates map[string]any
}

func (m *SessionWindowMockRepo) UpdateSessionWindow(_ context.Context, id int64, start, end *time.Time, status string) error {
	m.SessionWindowCalls = append(m.SessionWindowCalls, swCall{ID: id, Start: start, End: end, Status: status})
	return nil
}

func (m *SessionWindowMockRepo) UpdateSessionWindowEnd(_ context.Context, _ int64, _ time.Time) error {
	return nil
}

func (m *SessionWindowMockRepo) UpdateExtra(_ context.Context, id int64, updates map[string]any) error {
	m.UpdateExtraCalls = append(m.UpdateExtraCalls, UeCall{ID: id, Updates: updates})
	return nil
}

func (m *SessionWindowMockRepo) ClearRateLimit(_ context.Context, id int64) error {
	m.ClearRateLimitIDs = append(m.ClearRateLimitIDs, id)
	return nil
}

func (m *SessionWindowMockRepo) ClearAntigravityQuotaScopes(_ context.Context, _ int64) error {
	return nil
}

func (m *SessionWindowMockRepo) ClearModelRateLimits(_ context.Context, _ int64) error {
	return nil
}

func (m *SessionWindowMockRepo) ClearTempUnschedulable(_ context.Context, _ int64) error {
	return nil
}

func (m *SessionWindowMockRepo) Create(context.Context, *domain.Account) error { panic("unexpected") }

func (m *SessionWindowMockRepo) GetByID(context.Context, int64) (*domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) GetByIDs(context.Context, []int64) ([]*domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ExistsByID(context.Context, int64) (bool, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) GetByCRSAccountID(context.Context, string) (*domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) FindByExtraField(context.Context, string, any) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListCRSAccountIDs(context.Context) (map[string]int64, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) Update(context.Context, *domain.Account) error { panic("unexpected") }

func (m *SessionWindowMockRepo) Delete(context.Context, int64) error { panic("unexpected") }

func (m *SessionWindowMockRepo) List(context.Context, pagination.PaginationParams) ([]domain.Account, *pagination.PaginationResult, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListWithFilters(context.Context, pagination.PaginationParams, string, string, string, string, int64, string) ([]domain.Account, *pagination.PaginationResult, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListAllWithFilters(context.Context, string, string, string, string, int64, string) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListByGroup(context.Context, int64) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListActive(context.Context) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListOAuthRefreshCandidates(context.Context) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListByPlatform(context.Context, string) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) UpdateLastUsed(context.Context, int64) error { panic("unexpected") }

func (m *SessionWindowMockRepo) BatchUpdateLastUsed(context.Context, map[int64]time.Time) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) SetError(context.Context, int64, string) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ClearError(context.Context, int64) error { panic("unexpected") }

func (m *SessionWindowMockRepo) SetSchedulable(context.Context, int64, bool) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) AutoPauseExpiredAccounts(context.Context, time.Time) (int64, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) BindGroups(context.Context, int64, []int64) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListSchedulable(context.Context) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListSchedulableByGroupID(context.Context, int64) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListSchedulableByPlatform(context.Context, string) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListSchedulableByPlatforms(context.Context, []string) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListSchedulableByGroupIDAndPlatforms(context.Context, int64, []string) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListSchedulableUngroupedByPlatform(context.Context, string) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListSchedulableUngroupedByPlatforms(context.Context, []string) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListModelAvailabilityCandidates(context.Context, *int64, []string, bool) ([]domain.Account, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) SetRateLimited(context.Context, int64, time.Time) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) SetModelRateLimit(context.Context, int64, string, time.Time, ...string) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) SetOverloaded(context.Context, int64, time.Time) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) SetTempUnschedulable(context.Context, int64, time.Time, string) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) BulkUpdate(context.Context, []int64, domain.AccountBulkUpdate) (int64, error) {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) IncrementQuotaUsed(context.Context, int64, float64) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ResetQuotaUsed(context.Context, int64) error { panic("unexpected") }

func (m *SessionWindowMockRepo) RevertProxyFallback(context.Context, int64) error {
	panic("unexpected")
}

func (m *SessionWindowMockRepo) ListShadowsByParent(context.Context, int64) ([]*domain.Account, error) {
	panic("unexpected")
}
