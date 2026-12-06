package testutil

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type MockUserRepo struct {
	UpdateBalanceErr         error                                                     `json:"-" yaml:"-"`
	UpdateBalanceFn          func(ctx context.Context, id int64, amount float64) error `json:"-" yaml:"-"`
	deductBalanceFn          func(ctx context.Context, id int64, amount float64) error
	DeductAvailableBalanceFn func(ctx context.Context, id int64, amount float64) (float64, error) `json:"-" yaml:"-"`
	GetByIDUser              *domain.User                                                         `json:"-" yaml:"-"`
	getByIDErr               error
	Identities               []domain.UserAuthIdentityRecord `json:"-" yaml:"-"`
	unbindIdentityErr        error
	UnboundProviders         []string `json:"-" yaml:"-"`
	updateLastActiveErr      error
	UpdateLastActiveUserIDs  []int64                                            `json:"-" yaml:"-"`
	UpdateLastActiveAt       []time.Time                                        `json:"-" yaml:"-"`
	UpdateFn                 func(ctx context.Context, user *domain.User) error `json:"-" yaml:"-"`
	UpdateCalls              int                                                `json:"-" yaml:"-"`
	UpdateFields             []domain.UserUpdateFields                          `json:"-" yaml:"-"`
	upsertAvatarFn           func(ctx context.Context, userID int64, input domain.UpsertUserAvatarInput) (*domain.UserAvatar, error)
	UpsertAvatarArgs         []domain.UpsertUserAvatarInput `json:"-" yaml:"-"`
	deleteAvatarFn           func(ctx context.Context, userID int64) error
	DeleteAvatarIDs          []int64                                                             `json:"-" yaml:"-"`
	GetAvatarFn              func(ctx context.Context, userID int64) (*domain.UserAvatar, error) `json:"-" yaml:"-"`
	TxCalls                  int                                                                 `json:"-" yaml:"-"`
}

type mockUserRepoTxKey struct{}

type mockUserRepoTxState struct {
	getByIDUser      *domain.User
	upsertAvatarArgs []domain.UpsertUserAvatarInput
	deleteAvatarIDs  []int64
}

func (m *MockUserRepo) Create(context.Context, *domain.User) error { return nil }

func (m *MockUserRepo) CreateWithEmailAliasGuard(context.Context, *domain.User) error { return nil }

func (m *MockUserRepo) GetByID(ctx context.Context, _ int64) (*domain.User, error) {
	if m.getByIDErr != nil {
		return nil, m.getByIDErr
	}
	if txState, _ := ctx.Value(mockUserRepoTxKey{}).(*mockUserRepoTxState); txState != nil && txState.getByIDUser != nil {
		cloned := *txState.getByIDUser
		return &cloned, nil
	}
	if m.GetByIDUser != nil {
		cloned := *m.GetByIDUser
		return &cloned, nil
	}
	return &domain.User{}, nil
}

func (m *MockUserRepo) GetByEmail(context.Context, string) (*domain.User, error) {
	return &domain.User{}, nil
}

func (m *MockUserRepo) GetFirstAdmin(context.Context) (*domain.User, error) {
	return &domain.User{}, nil
}

func (m *MockUserRepo) Update(ctx context.Context, user *domain.User, fields domain.UserUpdateFields) error {
	m.UpdateCalls++
	m.UpdateFields = append(m.UpdateFields, fields)
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, user)
	}
	return nil
}

func (m *MockUserRepo) Delete(context.Context, int64) error { return nil }

func (m *MockUserRepo) GetUserAvatar(ctx context.Context, userID int64) (*domain.UserAvatar, error) {
	if m.GetAvatarFn != nil {
		return m.GetAvatarFn(ctx, userID)
	}
	return nil, nil
}

func (m *MockUserRepo) UpsertUserAvatar(ctx context.Context, userID int64, input domain.UpsertUserAvatarInput) (*domain.UserAvatar, error) {
	if txState, _ := ctx.Value(mockUserRepoTxKey{}).(*mockUserRepoTxState); txState != nil {
		txState.upsertAvatarArgs = append(txState.upsertAvatarArgs, input)
		if txState.getByIDUser != nil {
			txState.getByIDUser.AvatarURL = input.URL
			txState.getByIDUser.AvatarSource = input.StorageProvider
			txState.getByIDUser.AvatarMIME = input.ContentType
			txState.getByIDUser.AvatarByteSize = input.ByteSize
			txState.getByIDUser.AvatarSHA256 = input.SHA256
		}
		if m.upsertAvatarFn != nil {
			return m.upsertAvatarFn(ctx, userID, input)
		}
		return &domain.UserAvatar{
			StorageProvider: input.StorageProvider,
			StorageKey:      input.StorageKey,
			URL:             input.URL,
			ContentType:     input.ContentType,
			ByteSize:        input.ByteSize,
			SHA256:          input.SHA256,
		}, nil
	}
	m.UpsertAvatarArgs = append(m.UpsertAvatarArgs, input)
	if m.upsertAvatarFn != nil {
		return m.upsertAvatarFn(ctx, userID, input)
	}
	return &domain.UserAvatar{
		StorageProvider: input.StorageProvider,
		StorageKey:      input.StorageKey,
		URL:             input.URL,
		ContentType:     input.ContentType,
		ByteSize:        input.ByteSize,
		SHA256:          input.SHA256,
	}, nil
}

func (m *MockUserRepo) DeleteUserAvatar(ctx context.Context, userID int64) error {
	if txState, _ := ctx.Value(mockUserRepoTxKey{}).(*mockUserRepoTxState); txState != nil {
		txState.deleteAvatarIDs = append(txState.deleteAvatarIDs, userID)
		if txState.getByIDUser != nil {
			txState.getByIDUser.AvatarURL = ""
			txState.getByIDUser.AvatarSource = ""
			txState.getByIDUser.AvatarMIME = ""
			txState.getByIDUser.AvatarByteSize = 0
			txState.getByIDUser.AvatarSHA256 = ""
		}
		if m.deleteAvatarFn != nil {
			return m.deleteAvatarFn(ctx, userID)
		}
		return nil
	}
	m.DeleteAvatarIDs = append(m.DeleteAvatarIDs, userID)
	if m.deleteAvatarFn != nil {
		return m.deleteAvatarFn(ctx, userID)
	}
	return nil
}

func (m *MockUserRepo) List(context.Context, pagination.PaginationParams) ([]domain.User, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (m *MockUserRepo) ListWithFilters(context.Context, pagination.PaginationParams, domain.UserListFilters) ([]domain.User, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (m *MockUserRepo) UpdateBalance(ctx context.Context, id int64, amount float64) error {
	if m.UpdateBalanceFn != nil {
		return m.UpdateBalanceFn(ctx, id, amount)
	}
	return m.UpdateBalanceErr
}

func (m *MockUserRepo) UpdateUserLastActiveAt(_ context.Context, userID int64, activeAt time.Time) error {
	m.UpdateLastActiveUserIDs = append(m.UpdateLastActiveUserIDs, userID)
	m.UpdateLastActiveAt = append(m.UpdateLastActiveAt, activeAt)
	return m.updateLastActiveErr
}

func (m *MockUserRepo) DeductBalance(ctx context.Context, id int64, amount float64) error {
	if m.deductBalanceFn != nil {
		return m.deductBalanceFn(ctx, id, amount)
	}
	return nil
}

func (m *MockUserRepo) DeductAvailableBalance(ctx context.Context, id int64, amount float64) (float64, error) {
	if m.DeductAvailableBalanceFn != nil {
		return m.DeductAvailableBalanceFn(ctx, id, amount)
	}
	return amount, nil
}

func (m *MockUserRepo) AdjustBalance(ctx context.Context, id int64, delta float64) (domain.BalanceChange, error) {
	panic("unexpected AdjustBalance call")
}

func (m *MockUserRepo) SetBalance(ctx context.Context, id int64, value float64) (domain.BalanceChange, error) {
	panic("unexpected SetBalance call")
}

func (m *MockUserRepo) UpdateConcurrency(context.Context, int64, int) error { return nil }

func (m *MockUserRepo) ExistsByEmail(context.Context, string) (bool, error) { return false, nil }

func (m *MockUserRepo) ExistsByEmailAlias(context.Context, string) (bool, error) {
	return false, nil
}

func (m *MockUserRepo) RemoveGroupFromAllowedGroups(context.Context, int64) (int64, error) {
	return 0, nil
}

func (m *MockUserRepo) BatchSetConcurrency(context.Context, []int64, int) (int, error) { return 0, nil }

func (m *MockUserRepo) BatchAddConcurrency(context.Context, []int64, int) (int, error) { return 0, nil }

func (m *MockUserRepo) BatchUpdateLimits(context.Context, []int64, *int, *int, *domain.RequestSchedulingTier) (int, error) {
	return 0, nil
}

func (m *MockUserRepo) AddGroupToAllowedGroups(context.Context, int64, int64) error { return nil }

func (m *MockUserRepo) ListUserAuthIdentities(context.Context, int64) ([]domain.UserAuthIdentityRecord, error) {
	out := make([]domain.UserAuthIdentityRecord, len(m.Identities))
	copy(out, m.Identities)
	return out, nil
}

func (m *MockUserRepo) GetLatestUsedAtByUserIDs(context.Context, []int64) (map[int64]*time.Time, error) {
	return map[int64]*time.Time{}, nil
}

func (m *MockUserRepo) GetLatestUsedAtByUserID(context.Context, int64) (*time.Time, error) {
	return nil, nil
}

func (m *MockUserRepo) UpdateTotpSecret(context.Context, int64, *string) error { return nil }

func (m *MockUserRepo) EnableTotp(context.Context, int64) error { return nil }

func (m *MockUserRepo) DisableTotp(context.Context, int64) error { return nil }

func (m *MockUserRepo) RemoveGroupFromUserAllowedGroups(context.Context, int64, int64) error {
	return nil
}

func (m *MockUserRepo) UnbindUserAuthProvider(_ context.Context, _ int64, provider string) error {
	if m.unbindIdentityErr != nil {
		return m.unbindIdentityErr
	}
	m.UnboundProviders = append(m.UnboundProviders, provider)
	filtered := m.Identities[:0]
	for _, identity := range m.Identities {
		if identity.ProviderType == provider {
			continue
		}
		filtered = append(filtered, identity)
	}
	m.Identities = append([]domain.UserAuthIdentityRecord(nil), filtered...)
	return nil
}

func (m *MockUserRepo) GetByIDIncludeDeleted(ctx context.Context, id int64) (*domain.User, error) {
	return m.GetByID(ctx, id)
}

func (m *MockUserRepo) WithUserProfileIdentityTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	m.TxCalls++
	txState := &mockUserRepoTxState{
		upsertAvatarArgs: append([]domain.UpsertUserAvatarInput(nil), m.UpsertAvatarArgs...),
		deleteAvatarIDs:  append([]int64(nil), m.DeleteAvatarIDs...),
	}
	if m.GetByIDUser != nil {
		userCopy := *m.GetByIDUser
		txState.getByIDUser = &userCopy
	}
	err := fn(context.WithValue(ctx, mockUserRepoTxKey{}, txState))
	if err != nil {
		return err
	}
	m.GetByIDUser = txState.getByIDUser
	m.UpsertAvatarArgs = txState.upsertAvatarArgs
	m.DeleteAvatarIDs = txState.deleteAvatarIDs
	return nil
}
