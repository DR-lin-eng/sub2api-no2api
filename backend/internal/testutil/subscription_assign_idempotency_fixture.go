package testutil

import (
	"context"
	"strconv"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type GroupRepoNoop struct{}

func (GroupRepoNoop) Create(context.Context, *domain.Group) error { panic("unexpected Create call") }

func (GroupRepoNoop) GetByID(context.Context, int64) (*domain.Group, error) {
	panic("unexpected GetByID call")
}

func (GroupRepoNoop) GetByIDLite(context.Context, int64) (*domain.Group, error) {
	panic("unexpected GetByIDLite call")
}

func (GroupRepoNoop) Update(context.Context, *domain.Group) error { panic("unexpected Update call") }

func (GroupRepoNoop) Delete(context.Context, int64) error { panic("unexpected Delete call") }

func (GroupRepoNoop) DeleteCascade(context.Context, int64) ([]int64, error) {
	panic("unexpected DeleteCascade call")
}

func (GroupRepoNoop) List(context.Context, pagination.PaginationParams) ([]domain.Group, *pagination.PaginationResult, error) {
	panic("unexpected List call")
}

func (GroupRepoNoop) ListWithFilters(context.Context, pagination.PaginationParams, string, string, string, *bool) ([]domain.Group, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFilters call")
}

func (GroupRepoNoop) ListActive(context.Context) ([]domain.Group, error) {
	panic("unexpected ListActive call")
}

func (GroupRepoNoop) ListActiveByPlatform(context.Context, string) ([]domain.Group, error) {
	panic("unexpected ListActiveByPlatform call")
}

func (GroupRepoNoop) ExistsByName(context.Context, string) (bool, error) {
	panic("unexpected ExistsByName call")
}

func (GroupRepoNoop) GetAccountCount(context.Context, int64) (int64, int64, error) {
	panic("unexpected GetAccountCount call")
}

func (GroupRepoNoop) DeleteAccountGroupsByGroupID(context.Context, int64) (int64, error) {
	panic("unexpected DeleteAccountGroupsByGroupID call")
}

func (GroupRepoNoop) GetAccountIDsByGroupIDs(context.Context, []int64) ([]int64, error) {
	panic("unexpected GetAccountIDsByGroupIDs call")
}

func (GroupRepoNoop) BindAccountsToGroup(context.Context, int64, []int64) error {
	panic("unexpected BindAccountsToGroup call")
}

func (GroupRepoNoop) UpdateSortOrders(context.Context, []domain.GroupSortOrderUpdate) error {
	panic("unexpected UpdateSortOrders call")
}

type SubscriptionGroupRepoStub struct {
	GroupRepoNoop
	Group *domain.Group `json:"-" yaml:"-"`
}

func (s *SubscriptionGroupRepoStub) GetByID(context.Context, int64) (*domain.Group, error) {
	return s.Group, nil
}

type UserSubRepoNoop struct{}

func (UserSubRepoNoop) Create(context.Context, *domain.UserSubscription) error {
	panic("unexpected Create call")
}

func (UserSubRepoNoop) GetByID(context.Context, int64) (*domain.UserSubscription, error) {
	panic("unexpected GetByID call")
}

func (UserSubRepoNoop) GetByIDForUpdate(context.Context, int64) (*domain.UserSubscription, error) {
	panic("unexpected GetByIDForUpdate call")
}

func (UserSubRepoNoop) GetByIDIncludeDeleted(context.Context, int64) (*domain.UserSubscription, error) {
	panic("unexpected GetByIDIncludeDeleted call")
}

func (UserSubRepoNoop) GetByUserIDAndGroupID(context.Context, int64, int64) (*domain.UserSubscription, error) {
	panic("unexpected GetByUserIDAndGroupID call")
}

func (UserSubRepoNoop) GetActiveByUserIDAndGroupID(context.Context, int64, int64) (*domain.UserSubscription, error) {
	panic("unexpected GetActiveByUserIDAndGroupID call")
}

func (UserSubRepoNoop) Update(context.Context, *domain.UserSubscription) error {
	panic("unexpected Update call")
}

func (UserSubRepoNoop) Delete(context.Context, int64) error { panic("unexpected Delete call") }

func (UserSubRepoNoop) Restore(context.Context, int64, string) (*domain.UserSubscription, error) {
	panic("unexpected Restore call")
}

func (UserSubRepoNoop) ListByUserID(context.Context, int64) ([]domain.UserSubscription, error) {
	panic("unexpected ListByUserID call")
}

func (UserSubRepoNoop) ListActiveByUserID(context.Context, int64) ([]domain.UserSubscription, error) {
	panic("unexpected ListActiveByUserID call")
}

func (UserSubRepoNoop) ListByGroupID(context.Context, int64, pagination.PaginationParams) ([]domain.UserSubscription, *pagination.PaginationResult, error) {
	panic("unexpected ListByGroupID call")
}

func (UserSubRepoNoop) List(context.Context, pagination.PaginationParams, domain.UserSubscriptionListFilter) ([]domain.UserSubscription, *pagination.PaginationResult, error) {
	panic("unexpected List call")
}

func (UserSubRepoNoop) ExistsByUserIDAndGroupID(context.Context, int64, int64) (bool, error) {
	panic("unexpected ExistsByUserIDAndGroupID call")
}

func (UserSubRepoNoop) ExistsActiveByUserIDAndGroupID(context.Context, int64, int64) (bool, error) {
	panic("unexpected ExistsActiveByUserIDAndGroupID call")
}

func (UserSubRepoNoop) ExtendExpiry(context.Context, int64, time.Time) error {
	panic("unexpected ExtendExpiry call")
}

func (UserSubRepoNoop) UpdateStatus(context.Context, int64, string) error {
	panic("unexpected UpdateStatus call")
}

func (UserSubRepoNoop) UpdateNotes(context.Context, int64, string) error {
	panic("unexpected UpdateNotes call")
}

func (UserSubRepoNoop) ActivateWindows(context.Context, int64, time.Time, time.Time) error {
	panic("unexpected ActivateWindows call")
}

func (UserSubRepoNoop) ResetUsageWindows(context.Context, int64, bool, bool, bool, time.Time, time.Time) error {
	panic("unexpected ResetUsageWindows call")
}

func (UserSubRepoNoop) ResetDailyUsage(context.Context, int64, *time.Time, time.Time) error {
	panic("unexpected ResetDailyUsage call")
}

func (UserSubRepoNoop) ResetWeeklyUsage(context.Context, int64, *time.Time, time.Time) error {
	panic("unexpected ResetWeeklyUsage call")
}

func (UserSubRepoNoop) ResetMonthlyUsage(context.Context, int64, *time.Time, time.Time) error {
	panic("unexpected ResetMonthlyUsage call")
}

func (UserSubRepoNoop) IncrementUsage(context.Context, int64, float64) error {
	panic("unexpected IncrementUsage call")
}

func (UserSubRepoNoop) BatchUpdateExpiredStatus(context.Context) (int64, error) {
	panic("unexpected BatchUpdateExpiredStatus call")
}

type SubscriptionUserSubRepoStub struct {
	UserSubRepoNoop

	nextID      int64
	byID        map[int64]*domain.UserSubscription
	byUserGroup map[string]*domain.UserSubscription
	CreateCalls int `json:"-" yaml:"-"`
}

func NewSubscriptionUserSubRepoStub() *SubscriptionUserSubRepoStub {
	return &SubscriptionUserSubRepoStub{
		nextID:      1,
		byID:        make(map[int64]*domain.UserSubscription),
		byUserGroup: make(map[string]*domain.UserSubscription),
	}
}

func (s *SubscriptionUserSubRepoStub) key(userID, groupID int64) string {
	return strconvFormatInt(userID) + ":" + strconvFormatInt(groupID)
}

func (s *SubscriptionUserSubRepoStub) Seed(sub *domain.UserSubscription) {
	if sub == nil {
		return
	}
	cp := *sub
	if cp.ID == 0 {
		cp.ID = s.nextID
		s.nextID++
	}
	s.byID[cp.ID] = &cp
	s.byUserGroup[s.key(cp.UserID, cp.GroupID)] = &cp
}

func (s *SubscriptionUserSubRepoStub) ExistsByUserIDAndGroupID(_ context.Context, userID, groupID int64) (bool, error) {
	_, ok := s.byUserGroup[s.key(userID, groupID)]
	return ok, nil
}

func (s *SubscriptionUserSubRepoStub) GetByUserIDAndGroupID(_ context.Context, userID, groupID int64) (*domain.UserSubscription, error) {
	sub := s.byUserGroup[s.key(userID, groupID)]
	if sub == nil {
		return nil, domain.ErrSubscriptionNotFound
	}
	cp := *sub
	return &cp, nil
}

func (s *SubscriptionUserSubRepoStub) Create(_ context.Context, sub *domain.UserSubscription) error {
	if sub == nil {
		return nil
	}
	s.CreateCalls++
	cp := *sub
	if cp.ID == 0 {
		cp.ID = s.nextID
		s.nextID++
	}
	sub.ID = cp.ID
	s.byID[cp.ID] = &cp
	s.byUserGroup[s.key(cp.UserID, cp.GroupID)] = &cp
	return nil
}

func (s *SubscriptionUserSubRepoStub) GetByID(_ context.Context, id int64) (*domain.UserSubscription, error) {
	sub := s.byID[id]
	if sub == nil {
		return nil, domain.ErrSubscriptionNotFound
	}
	cp := *sub
	return &cp, nil
}

func (s *SubscriptionUserSubRepoStub) GetByIDForUpdate(ctx context.Context, id int64) (*domain.UserSubscription, error) {
	return s.GetByID(ctx, id)
}

func (s *SubscriptionUserSubRepoStub) Update(_ context.Context, sub *domain.UserSubscription) error {
	if sub == nil {
		return domain.ErrSubscriptionNilInput
	}
	existing := s.byID[sub.ID]
	if existing == nil {
		return domain.ErrSubscriptionNotFound
	}
	oldKey := s.key(existing.UserID, existing.GroupID)
	cp := *sub
	s.byID[cp.ID] = &cp
	if oldKey != s.key(cp.UserID, cp.GroupID) {
		delete(s.byUserGroup, oldKey)
	}
	s.byUserGroup[s.key(cp.UserID, cp.GroupID)] = &cp
	return nil
}

func strconvFormatInt(v int64) string {
	return strconv.FormatInt(v, 10)
}
