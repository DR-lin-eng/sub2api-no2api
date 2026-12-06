package testutil

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type RedeemRepoStub struct {
	DeleteErrByID map[int64]error `json:"-" yaml:"-"`
	DeletedIDs    []int64         `json:"-" yaml:"-"`

	BatchUpdateIDs    []int64                            `json:"-" yaml:"-"`
	BatchUpdateFields domain.RedeemCodeBatchUpdateFields `json:"-" yaml:"-"`
	batchUpdateResult int64
	batchUpdateErr    error
	BatchUpdateCalled bool `json:"-" yaml:"-"`
}

func (s *RedeemRepoStub) Create(ctx context.Context, code *domain.RedeemCode) error {
	panic("unexpected Create call")
}

func (s *RedeemRepoStub) CreateBatch(ctx context.Context, codes []domain.RedeemCode) error {
	panic("unexpected CreateBatch call")
}

func (s *RedeemRepoStub) GetByID(ctx context.Context, id int64) (*domain.RedeemCode, error) {
	panic("unexpected GetByID call")
}

func (s *RedeemRepoStub) GetByIDs(ctx context.Context, ids []int64) ([]domain.RedeemCode, error) {
	panic("unexpected GetByIDs call")
}

func (s *RedeemRepoStub) GetByCode(ctx context.Context, code string) (*domain.RedeemCode, error) {
	panic("unexpected GetByCode call")
}

func (s *RedeemRepoStub) Update(ctx context.Context, code *domain.RedeemCode) error {
	panic("unexpected Update call")
}

func (s *RedeemRepoStub) BatchUpdate(ctx context.Context, ids []int64, fields domain.RedeemCodeBatchUpdateFields) (int64, error) {
	s.BatchUpdateCalled = true
	s.BatchUpdateIDs = append([]int64(nil), ids...)
	s.BatchUpdateFields = fields
	if s.batchUpdateErr != nil {
		return 0, s.batchUpdateErr
	}
	if s.batchUpdateResult != 0 {
		return s.batchUpdateResult, nil
	}
	return int64(len(ids)), nil
}

func (s *RedeemRepoStub) Delete(ctx context.Context, id int64) error {
	s.DeletedIDs = append(s.DeletedIDs, id)
	if s.DeleteErrByID != nil {
		if err, ok := s.DeleteErrByID[id]; ok {
			return err
		}
	}
	return nil
}

func (s *RedeemRepoStub) Use(ctx context.Context, id, userID int64) error {
	panic("unexpected Use call")
}

func (s *RedeemRepoStub) List(ctx context.Context, params pagination.PaginationParams) ([]domain.RedeemCode, *pagination.PaginationResult, error) {
	panic("unexpected List call")
}

func (s *RedeemRepoStub) ListWithFilters(ctx context.Context, params pagination.PaginationParams, codeType, status, search string) ([]domain.RedeemCode, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFilters call")
}

func (s *RedeemRepoStub) ListByUser(ctx context.Context, userID int64, limit int) ([]domain.RedeemCode, error) {
	panic("unexpected ListByUser call")
}

func (s *RedeemRepoStub) ListByUserPaginated(ctx context.Context, userID int64, params pagination.PaginationParams, codeType string) ([]domain.RedeemCode, *pagination.PaginationResult, error) {
	panic("unexpected ListByUserPaginated call")
}

func (s *RedeemRepoStub) SumPositiveBalanceByUser(ctx context.Context, userID int64) (float64, error) {
	panic("unexpected SumPositiveBalanceByUser call")
}

type UserRepoStub struct {
	User           *domain.User   `json:"-" yaml:"-"`
	GetErr         error          `json:"-" yaml:"-"`
	CreateErr      error          `json:"-" yaml:"-"`
	DeleteErr      error          `json:"-" yaml:"-"`
	Exists         bool           `json:"-" yaml:"-"`
	ExistsErr      error          `json:"-" yaml:"-"`
	AliasExists    bool           `json:"-" yaml:"-"`
	AliasErr       error          `json:"-" yaml:"-"`
	GuardedCreates int            `json:"-" yaml:"-"`
	NextID         int64          `json:"-" yaml:"-"`
	Created        []*domain.User `json:"-" yaml:"-"`
	updated        []*domain.User
	DeletedIDs     []int64                 `json:"-" yaml:"-"`
	UsersByEmail   map[string]*domain.User `json:"-" yaml:"-"`
	getByEmailErr  error
}

func (s *UserRepoStub) Create(ctx context.Context, user *domain.User) error {
	if s.CreateErr != nil {
		return s.CreateErr
	}
	if s.NextID != 0 && user.ID == 0 {
		user.ID = s.NextID
	}
	s.Created = append(s.Created, user)
	if s.UsersByEmail == nil {
		s.UsersByEmail = make(map[string]*domain.User)
	}
	s.UsersByEmail[user.Email] = user
	s.User = user
	return nil
}

func (s *UserRepoStub) GetByID(ctx context.Context, id int64) (*domain.User, error) {
	if s.GetErr != nil {
		return nil, s.GetErr
	}
	if s.User == nil {
		return nil, domain.ErrUserNotFound
	}
	return s.User, nil
}

func (s *UserRepoStub) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	if s.getByEmailErr != nil {
		return nil, s.getByEmailErr
	}
	if s.UsersByEmail != nil {
		if user, ok := s.UsersByEmail[email]; ok {
			return user, nil
		}
	}
	if s.User != nil && s.User.Email == email {
		return s.User, nil
	}
	return nil, domain.ErrUserNotFound
}

func (s *UserRepoStub) GetFirstAdmin(ctx context.Context) (*domain.User, error) {
	panic("unexpected GetFirstAdmin call")
}

func (s *UserRepoStub) Update(ctx context.Context, user *domain.User, fields domain.UserUpdateFields) error {
	s.updated = append(s.updated, user)
	if s.UsersByEmail == nil {
		s.UsersByEmail = make(map[string]*domain.User)
	}
	s.UsersByEmail[user.Email] = user
	s.User = user
	return nil
}

func (s *UserRepoStub) Delete(ctx context.Context, id int64) error {
	s.DeletedIDs = append(s.DeletedIDs, id)
	return s.DeleteErr
}

func (s *UserRepoStub) GetUserAvatar(ctx context.Context, userID int64) (*domain.UserAvatar, error) {
	panic("unexpected GetUserAvatar call")
}

func (s *UserRepoStub) UpsertUserAvatar(ctx context.Context, userID int64, input domain.UpsertUserAvatarInput) (*domain.UserAvatar, error) {
	panic("unexpected UpsertUserAvatar call")
}

func (s *UserRepoStub) DeleteUserAvatar(ctx context.Context, userID int64) error {
	panic("unexpected DeleteUserAvatar call")
}

func (s *UserRepoStub) List(ctx context.Context, params pagination.PaginationParams) ([]domain.User, *pagination.PaginationResult, error) {
	panic("unexpected List call")
}

func (s *UserRepoStub) ListWithFilters(ctx context.Context, params pagination.PaginationParams, filters domain.UserListFilters) ([]domain.User, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFilters call")
}

func (s *UserRepoStub) GetLatestUsedAtByUserIDs(ctx context.Context, userIDs []int64) (map[int64]*time.Time, error) {
	panic("unexpected GetLatestUsedAtByUserIDs call")
}

func (s *UserRepoStub) GetLatestUsedAtByUserID(ctx context.Context, userID int64) (*time.Time, error) {
	panic("unexpected GetLatestUsedAtByUserID call")
}

func (s *UserRepoStub) UpdateUserLastActiveAt(ctx context.Context, userID int64, activeAt time.Time) error {
	panic("unexpected UpdateUserLastActiveAt call")
}

func (s *UserRepoStub) UpdateBalance(ctx context.Context, id int64, amount float64) error {
	panic("unexpected UpdateBalance call")
}

func (s *UserRepoStub) DeductBalance(ctx context.Context, id int64, amount float64) error {
	panic("unexpected DeductBalance call")
}

func (s *UserRepoStub) AdjustBalance(ctx context.Context, id int64, delta float64) (domain.BalanceChange, error) {
	panic("unexpected AdjustBalance call")
}

func (s *UserRepoStub) SetBalance(ctx context.Context, id int64, value float64) (domain.BalanceChange, error) {
	panic("unexpected SetBalance call")
}

func (s *UserRepoStub) UpdateConcurrency(ctx context.Context, id int64, amount int) error {
	panic("unexpected UpdateConcurrency call")
}

func (s *UserRepoStub) BatchSetConcurrency(context.Context, []int64, int) (int, error) { return 0, nil }

func (s *UserRepoStub) BatchAddConcurrency(context.Context, []int64, int) (int, error) { return 0, nil }

func (s *UserRepoStub) BatchUpdateLimits(context.Context, []int64, *int, *int, *domain.RequestSchedulingTier) (int, error) {
	return 0, nil
}

func (s *UserRepoStub) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	if s.ExistsErr != nil {
		return false, s.ExistsErr
	}
	return s.Exists, nil
}

func (s *UserRepoStub) ExistsByEmailAlias(ctx context.Context, email string) (bool, error) {
	if s.AliasErr != nil {
		return false, s.AliasErr
	}
	return s.AliasExists, nil
}

func (s *UserRepoStub) RemoveGroupFromAllowedGroups(ctx context.Context, groupID int64) (int64, error) {
	panic("unexpected RemoveGroupFromAllowedGroups call")
}

func (s *UserRepoStub) RemoveGroupFromUserAllowedGroups(ctx context.Context, userID int64, groupID int64) error {
	panic("unexpected RemoveGroupFromUserAllowedGroups call")
}

func (s *UserRepoStub) AddGroupToAllowedGroups(ctx context.Context, userID int64, groupID int64) error {
	panic("unexpected AddGroupToAllowedGroups call")
}

func (s *UserRepoStub) ListUserAuthIdentities(ctx context.Context, userID int64) ([]domain.UserAuthIdentityRecord, error) {
	panic("unexpected ListUserAuthIdentities call")
}

func (s *UserRepoStub) UnbindUserAuthProvider(context.Context, int64, string) error {
	panic("unexpected UnbindUserAuthProvider call")
}

func (s *UserRepoStub) UpdateTotpSecret(ctx context.Context, userID int64, encryptedSecret *string) error {
	panic("unexpected UpdateTotpSecret call")
}

func (s *UserRepoStub) EnableTotp(ctx context.Context, userID int64) error {
	panic("unexpected EnableTotp call")
}

func (s *UserRepoStub) DisableTotp(ctx context.Context, userID int64) error {
	panic("unexpected DisableTotp call")
}

func (s *UserRepoStub) GetByIDIncludeDeleted(ctx context.Context, id int64) (*domain.User, error) {
	return s.GetByID(ctx, id)
}

func (s *UserRepoStub) CreateWithEmailAliasGuard(ctx context.Context, user *domain.User) error {
	s.GuardedCreates++
	if s.AliasErr != nil {
		return s.AliasErr
	}
	if s.AliasExists {
		return domain.ErrEmailExists
	}
	return s.Create(ctx, user)
}

type ProxyRepoStub struct {
	DeleteErr    error `json:"-" yaml:"-"`
	countErr     error
	AccountCount int64   `json:"-" yaml:"-"`
	DeletedIDs   []int64 `json:"-" yaml:"-"`
}

func (s *ProxyRepoStub) Create(ctx context.Context, proxy *domain.Proxy) error {
	panic("unexpected Create call")
}

func (s *ProxyRepoStub) GetByID(ctx context.Context, id int64) (*domain.Proxy, error) {
	panic("unexpected GetByID call")
}

func (s *ProxyRepoStub) ListByIDs(ctx context.Context, ids []int64) ([]domain.Proxy, error) {
	panic("unexpected ListByIDs call")
}

func (s *ProxyRepoStub) Update(ctx context.Context, proxy *domain.Proxy) error {
	panic("unexpected Update call")
}

func (s *ProxyRepoStub) Delete(ctx context.Context, id int64) error {
	s.DeletedIDs = append(s.DeletedIDs, id)
	return s.DeleteErr
}

func (s *ProxyRepoStub) List(ctx context.Context, params pagination.PaginationParams) ([]domain.Proxy, *pagination.PaginationResult, error) {
	panic("unexpected List call")
}

func (s *ProxyRepoStub) ListWithFilters(ctx context.Context, params pagination.PaginationParams, protocol, status, search string) ([]domain.Proxy, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFilters call")
}

func (s *ProxyRepoStub) ListActive(ctx context.Context) ([]domain.Proxy, error) {
	panic("unexpected ListActive call")
}

func (s *ProxyRepoStub) ListActiveWithAccountCount(ctx context.Context) ([]domain.ProxyWithAccountCount, error) {
	panic("unexpected ListActiveWithAccountCount call")
}

func (s *ProxyRepoStub) ListWithFiltersAndAccountCount(ctx context.Context, params pagination.PaginationParams, protocol, status, search string) ([]domain.ProxyWithAccountCount, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFiltersAndAccountCount call")
}

func (s *ProxyRepoStub) ExistsByHostPortAuth(ctx context.Context, host string, port int, username, password string) (bool, error) {
	panic("unexpected ExistsByHostPortAuth call")
}

func (s *ProxyRepoStub) CountAccountsByProxyID(ctx context.Context, proxyID int64) (int64, error) {
	if s.countErr != nil {
		return 0, s.countErr
	}
	return s.AccountCount, nil
}

func (s *ProxyRepoStub) ListAccountSummariesByProxyID(ctx context.Context, proxyID int64) ([]domain.ProxyAccountSummary, error) {
	panic("unexpected ListAccountSummariesByProxyID call")
}

func (s *ProxyRepoStub) SweepExpiredProxies(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}

func (s *ProxyRepoStub) ListAllForFallback(_ context.Context) ([]domain.Proxy, error) {
	return nil, nil
}

func (s *ProxyRepoStub) CountExpired(_ context.Context) (int64, error) {
	return 0, nil
}

func (s *ProxyRepoStub) CountExpiringSoon(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}
