package testutil

import (
	"context"
	"fmt"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type ensureEmailCall struct {
	userID int64
	email  string
}

type replaceEmailCall struct {
	userID   int64
	oldEmail string
	newEmail string
}

type EmailSyncRepoStub struct {
	User         *domain.User `json:"-" yaml:"-"`
	NextID       int64        `json:"-" yaml:"-"`
	UpdateCalls  int          `json:"-" yaml:"-"`
	created      []*domain.User
	updated      []*domain.User
	EnsureCalls  []ensureEmailCall  `json:"-" yaml:"-"`
	ReplaceCalls []replaceEmailCall `json:"-" yaml:"-"`
	EnsureErr    error              `json:"-" yaml:"-"`
	ReplaceErr   error              `json:"-" yaml:"-"`
}

func (s *EmailSyncRepoStub) CreateWithEmailAliasGuard(ctx context.Context, user *domain.User) error {
	return s.Create(ctx, user)
}

func (s *EmailSyncRepoStub) Create(_ context.Context, user *domain.User) error {
	if s.NextID != 0 && user.ID == 0 {
		user.ID = s.NextID
	}
	s.created = append(s.created, user)
	s.User = user
	return nil
}

func (s *EmailSyncRepoStub) GetByID(_ context.Context, _ int64) (*domain.User, error) {
	if s.User == nil {
		return nil, domain.ErrUserNotFound
	}
	cloned := *s.User
	return &cloned, nil
}

func (s *EmailSyncRepoStub) GetByEmail(_ context.Context, _ string) (*domain.User, error) {
	return nil, domain.ErrUserNotFound
}

func (s *EmailSyncRepoStub) GetFirstAdmin(context.Context) (*domain.User, error) {
	return nil, fmt.Errorf("unexpected GetFirstAdmin call")
}

func (s *EmailSyncRepoStub) Update(_ context.Context, user *domain.User, _ domain.UserUpdateFields) error {
	s.UpdateCalls++
	s.updated = append(s.updated, user)
	s.User = user
	return nil
}

func (s *EmailSyncRepoStub) Delete(context.Context, int64) error { return nil }

func (s *EmailSyncRepoStub) GetUserAvatar(context.Context, int64) (*domain.UserAvatar, error) {
	return nil, fmt.Errorf("unexpected GetUserAvatar call")
}

func (s *EmailSyncRepoStub) UpsertUserAvatar(context.Context, int64, domain.UpsertUserAvatarInput) (*domain.UserAvatar, error) {
	return nil, fmt.Errorf("unexpected UpsertUserAvatar call")
}

func (s *EmailSyncRepoStub) DeleteUserAvatar(context.Context, int64) error {
	return fmt.Errorf("unexpected DeleteUserAvatar call")
}

func (s *EmailSyncRepoStub) List(context.Context, pagination.PaginationParams) ([]domain.User, *pagination.PaginationResult, error) {
	return nil, nil, fmt.Errorf("unexpected List call")
}

func (s *EmailSyncRepoStub) ListWithFilters(context.Context, pagination.PaginationParams, domain.UserListFilters) ([]domain.User, *pagination.PaginationResult, error) {
	return nil, nil, fmt.Errorf("unexpected ListWithFilters call")
}

func (s *EmailSyncRepoStub) GetLatestUsedAtByUserIDs(context.Context, []int64) (map[int64]*time.Time, error) {
	return map[int64]*time.Time{}, nil
}

func (s *EmailSyncRepoStub) GetLatestUsedAtByUserID(context.Context, int64) (*time.Time, error) {
	return nil, nil
}

func (s *EmailSyncRepoStub) UpdateUserLastActiveAt(context.Context, int64, time.Time) error {
	return nil
}

func (s *EmailSyncRepoStub) UpdateBalance(context.Context, int64, float64) error { return nil }

func (s *EmailSyncRepoStub) DeductBalance(context.Context, int64, float64) error { return nil }

func (s *EmailSyncRepoStub) UpdateConcurrency(context.Context, int64, int) error { return nil }

func (s *EmailSyncRepoStub) ExistsByEmail(context.Context, string) (bool, error) { return false, nil }

func (s *EmailSyncRepoStub) ExistsByEmailAlias(context.Context, string) (bool, error) {
	return false, nil
}

func (s *EmailSyncRepoStub) AdjustBalance(ctx context.Context, id int64, delta float64) (domain.BalanceChange, error) {
	panic("unexpected AdjustBalance call")
}

func (s *EmailSyncRepoStub) SetBalance(ctx context.Context, id int64, value float64) (domain.BalanceChange, error) {
	panic("unexpected SetBalance call")
}

func (s *EmailSyncRepoStub) RemoveGroupFromAllowedGroups(context.Context, int64) (int64, error) {
	return 0, nil
}

func (s *EmailSyncRepoStub) BatchSetConcurrency(context.Context, []int64, int) (int, error) {
	return 0, nil
}

func (s *EmailSyncRepoStub) BatchAddConcurrency(context.Context, []int64, int) (int, error) {
	return 0, nil
}

func (s *EmailSyncRepoStub) BatchUpdateLimits(context.Context, []int64, *int, *int, *domain.RequestSchedulingTier) (int, error) {
	return 0, nil
}

func (s *EmailSyncRepoStub) AddGroupToAllowedGroups(context.Context, int64, int64) error { return nil }

func (s *EmailSyncRepoStub) RemoveGroupFromUserAllowedGroups(context.Context, int64, int64) error {
	return nil
}

func (s *EmailSyncRepoStub) ListUserAuthIdentities(context.Context, int64) ([]domain.UserAuthIdentityRecord, error) {
	return nil, nil
}

func (s *EmailSyncRepoStub) UnbindUserAuthProvider(context.Context, int64, string) error { return nil }

func (s *EmailSyncRepoStub) UpdateTotpSecret(context.Context, int64, *string) error { return nil }

func (s *EmailSyncRepoStub) EnableTotp(context.Context, int64) error { return nil }

func (s *EmailSyncRepoStub) DisableTotp(context.Context, int64) error { return nil }

func (s *EmailSyncRepoStub) GetByIDIncludeDeleted(ctx context.Context, id int64) (*domain.User, error) {
	return s.GetByID(ctx, id)
}

func (s *EmailSyncRepoStub) EnsureEmailAuthIdentity(_ context.Context, userID int64, email string) error {
	s.EnsureCalls = append(s.EnsureCalls, ensureEmailCall{userID: userID, email: email})
	return s.EnsureErr
}

func (s *EmailSyncRepoStub) ReplaceEmailAuthIdentity(_ context.Context, userID int64, oldEmail, newEmail string) error {
	s.ReplaceCalls = append(s.ReplaceCalls, replaceEmailCall{
		userID:   userID,
		oldEmail: oldEmail,
		newEmail: newEmail,
	})
	return s.ReplaceErr
}
