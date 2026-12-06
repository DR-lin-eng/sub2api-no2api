package testutil

import (
	"context"
	"reflect"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
)

type TokenRefreshAccountRepo struct {
	MockAccountRepoForGemini
	UpdateCalls                  int    `json:"-" yaml:"-"`
	FullUpdateCalls              int    `json:"-" yaml:"-"`
	UpdateCredentialsCalls       int    `json:"-" yaml:"-"`
	SetErrorCalls                int    `json:"-" yaml:"-"`
	ClearTempCalls               int    `json:"-" yaml:"-"`
	SetTempUnschedCalls          int    `json:"-" yaml:"-"`
	UpdateExtraCalls             int    `json:"-" yaml:"-"`
	LastErrorMessage             string `json:"-" yaml:"-"`
	lastTempUnschedReason        string
	LastExtraUpdates             map[string]any `json:"-" yaml:"-"`
	lastAccount                  *domain.Account
	UpdateErr                    error              `json:"-" yaml:"-"`
	CancelOnUpdate               context.CancelFunc `json:"-" yaml:"-"`
	ConditionalErrorCalls        int                `json:"-" yaml:"-"`
	ConditionalTempCalls         int                `json:"-" yaml:"-"`
	ConditionalSuccessCalls      int                `json:"-" yaml:"-"`
	ConditionalErrorErr          error              `json:"-" yaml:"-"`
	ConditionalTempErr           error              `json:"-" yaml:"-"`
	ConditionalSuccessErr        error              `json:"-" yaml:"-"`
	SnapshotReads                bool               `json:"-" yaml:"-"`
	RespectReadContext           bool               `json:"-" yaml:"-"`
	getByIDCalls                 int
	DurableReadDelay             time.Duration `json:"-" yaml:"-"`
	MutateSchedulingOnSuccessCAS bool          `json:"-" yaml:"-"`
	ReauthorizeOnErrorCAS        bool          `json:"-" yaml:"-"`
	ReauthorizeOnTempCAS         bool          `json:"-" yaml:"-"`
	RepairProxyOnErrorCAS        bool          `json:"-" yaml:"-"`
	RepairProxyOnTempCAS         bool          `json:"-" yaml:"-"`
	SetErrorErr                  error         `json:"-" yaml:"-"`
	SetTempUnschedErr            error         `json:"-" yaml:"-"`
	BeforeConditionalState       func()        `json:"-" yaml:"-"`
	OpenAISuccessCASCalls        int           `json:"-" yaml:"-"`
	OpenAIPersistCtxErr          error         `json:"-" yaml:"-"`
	OpenAIPersistDeadline        time.Time     `json:"-" yaml:"-"`
}

func (r *TokenRefreshAccountRepo) Update(ctx context.Context, account *domain.Account) error {
	r.UpdateCalls++
	r.FullUpdateCalls++
	r.lastAccount = account
	return r.UpdateErr
}

func (r *TokenRefreshAccountRepo) UpdateCredentials(ctx context.Context, id int64, credentials map[string]any) error {
	r.UpdateCalls++
	r.UpdateCredentialsCalls++
	if r.UpdateErr != nil {
		return r.UpdateErr
	}
	cloned := maputil.ShallowCopyMap(credentials)
	if r.AccountsByID != nil {
		if acc, ok := r.AccountsByID[id]; ok && acc != nil {
			acc.Credentials = cloned
			r.lastAccount = acc
			if r.CancelOnUpdate != nil {
				r.CancelOnUpdate()
			}
			return nil
		}
	}
	r.lastAccount = &domain.Account{ID: id, Credentials: cloned}
	if r.CancelOnUpdate != nil {
		r.CancelOnUpdate()
	}
	return nil
}

func (r *TokenRefreshAccountRepo) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	if r.RespectReadContext && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.getByIDCalls++
	if r.getByIDCalls > 1 && r.DurableReadDelay > 0 {
		timer := time.NewTimer(r.DurableReadDelay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	account, err := r.MockAccountRepoForGemini.GetByID(ctx, id)
	if err != nil || !r.SnapshotReads {
		return account, err
	}
	return domain.SnapshotOAuthRefreshAccount(account), nil
}

func (r *TokenRefreshAccountRepo) SetError(ctx context.Context, id int64, errorMsg string) error {
	r.SetErrorCalls++
	r.LastErrorMessage = errorMsg
	return r.SetErrorErr
}

func (r *TokenRefreshAccountRepo) ClearTempUnschedulable(ctx context.Context, id int64) error {
	r.ClearTempCalls++
	return nil
}

func (r *TokenRefreshAccountRepo) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	r.SetTempUnschedCalls++
	r.lastTempUnschedReason = reason
	return r.SetTempUnschedErr
}

func (r *TokenRefreshAccountRepo) SetGrokCredentialErrorIfMatch(
	_ context.Context,
	id int64,
	snapshot ports.GrokCredentialMutationSnapshot,
	errorMsg string,
) (bool, error) {
	if r.BeforeConditionalState != nil {
		hook := r.BeforeConditionalState
		r.BeforeConditionalState = nil
		hook()
	}
	account := r.AccountsByID[id]
	if !GrokCredentialSnapshotMatchesAccount(account, snapshot) ||
		(errorMsg == string(domain.GrokCredentialReasonProxyInvalid) && account.Proxy != nil) {
		return false, nil
	}
	r.SetErrorCalls++
	r.LastErrorMessage = errorMsg
	if r.SetErrorErr != nil {
		return false, r.SetErrorErr
	}
	account.Status = domain.StatusError
	account.Schedulable = false
	account.ErrorMessage = errorMsg
	return true, nil
}

func (r *TokenRefreshAccountRepo) SetGrokCredentialTempUnschedulableIfMatch(
	_ context.Context,
	id int64,
	snapshot ports.GrokCredentialMutationSnapshot,
	until time.Time,
	reason string,
) (bool, error) {
	if r.BeforeConditionalState != nil {
		hook := r.BeforeConditionalState
		r.BeforeConditionalState = nil
		hook()
	}
	account := r.AccountsByID[id]
	if !GrokCredentialSnapshotMatchesAccount(account, snapshot) {
		return false, nil
	}
	r.SetTempUnschedCalls++
	r.lastTempUnschedReason = reason
	if r.SetTempUnschedErr != nil {
		return false, r.SetTempUnschedErr
	}
	value := until
	account.TempUnschedulableUntil = &value
	return true, nil
}

func (r *TokenRefreshAccountRepo) SetGrokOAuthRefreshErrorIfCredentialsUnchanged(
	_ context.Context,
	id int64,
	expectedCredentials map[string]any,
	expectedProxyID *int64,
	errorMsg string,
) (bool, error) {
	r.ConditionalErrorCalls++
	if r.ConditionalErrorErr != nil {
		return false, r.ConditionalErrorErr
	}
	account := r.AccountsByID[id]
	if account == nil {
		return false, nil
	}
	if r.ReauthorizeOnErrorCAS {
		r.ReauthorizeOnErrorCAS = false
		account.Credentials = map[string]any{
			"access_token":   "fresh-access",
			"refresh_token":  "fresh-refresh",
			"_token_version": int64(2),
		}
		account.Status = domain.StatusActive
		account.Schedulable = true
	}
	if r.RepairProxyOnErrorCAS {
		r.RepairProxyOnErrorCAS = false
		proxyID := int64(902)
		account.ProxyID = &proxyID
	}
	if account.Status != domain.StatusActive || account.Platform != domain.PlatformGrok || account.Type != domain.AccountTypeOAuth ||
		!reflect.DeepEqual(account.Credentials, expectedCredentials) || !reflect.DeepEqual(account.ProxyID, expectedProxyID) {
		return false, nil
	}
	r.SetErrorCalls++
	r.LastErrorMessage = errorMsg
	account.Status = domain.StatusError
	account.Schedulable = false
	account.ErrorMessage = errorMsg
	return true, nil
}

func (r *TokenRefreshAccountRepo) UpdateGrokOAuthCredentialsIfUnchanged(
	_ context.Context,
	id int64,
	expectedCredentials map[string]any,
	expectedProxyID *int64,
	credentials map[string]any,
) (bool, error) {
	r.ConditionalSuccessCalls++
	if r.ConditionalSuccessErr != nil {
		return false, r.ConditionalSuccessErr
	}
	account := r.AccountsByID[id]
	if account != nil && r.MutateSchedulingOnSuccessCAS {
		r.MutateSchedulingOnSuccessCAS = false
		account.Status = domain.StatusDisabled
		account.Schedulable = false
		resetAt := time.Now().Add(30 * time.Minute)
		account.RateLimitResetAt = &resetAt
	}
	if account == nil || account.Platform != domain.PlatformGrok ||
		account.Type != domain.AccountTypeOAuth || !reflect.DeepEqual(account.Credentials, expectedCredentials) ||
		!reflect.DeepEqual(account.ProxyID, expectedProxyID) {
		return false, nil
	}
	r.UpdateCalls++
	r.UpdateCredentialsCalls++
	account.Credentials = maputil.ShallowCopyMap(credentials)
	r.lastAccount = account
	if r.CancelOnUpdate != nil {
		r.CancelOnUpdate()
	}
	return true, nil
}

func (r *TokenRefreshAccountRepo) UpdateOpenAIOAuthCredentialsIfUnchanged(
	ctx context.Context,
	id int64,
	expectedCredentials map[string]any,
	expectedProxyID *int64,
	credentials map[string]any,
) (bool, error) {
	r.OpenAISuccessCASCalls++
	r.OpenAIPersistCtxErr = ctx.Err()
	r.OpenAIPersistDeadline, _ = ctx.Deadline()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if r.ConditionalSuccessErr != nil {
		return false, r.ConditionalSuccessErr
	}
	account := r.AccountsByID[id]
	if account == nil || account.Platform != domain.PlatformOpenAI || account.Type != domain.AccountTypeOAuth ||
		account.IsCredentialShadow() || !reflect.DeepEqual(account.Credentials, expectedCredentials) ||
		!reflect.DeepEqual(account.ProxyID, expectedProxyID) {
		return false, nil
	}
	r.UpdateCalls++
	r.UpdateCredentialsCalls++
	account.Credentials = maputil.ShallowCopyMap(credentials)
	r.lastAccount = account
	return true, nil
}

func (r *TokenRefreshAccountRepo) SetGrokOAuthRefreshTempUnschedulableIfCredentialsUnchanged(
	_ context.Context,
	id int64,
	expectedCredentials map[string]any,
	expectedProxyID *int64,
	until time.Time,
	reason string,
) (bool, error) {
	r.ConditionalTempCalls++
	if r.ConditionalTempErr != nil {
		return false, r.ConditionalTempErr
	}
	account := r.AccountsByID[id]
	if account == nil {
		return false, nil
	}
	if r.ReauthorizeOnTempCAS {
		r.ReauthorizeOnTempCAS = false
		account.Credentials = map[string]any{
			"access_token":   "fresh-access",
			"refresh_token":  "fresh-refresh",
			"_token_version": int64(2),
		}
		account.Status = domain.StatusActive
		account.Schedulable = true
	}
	if r.RepairProxyOnTempCAS {
		r.RepairProxyOnTempCAS = false
		proxyID := int64(902)
		account.ProxyID = &proxyID
	}
	if account.Status != domain.StatusActive || account.Platform != domain.PlatformGrok || account.Type != domain.AccountTypeOAuth ||
		!reflect.DeepEqual(account.Credentials, expectedCredentials) || !reflect.DeepEqual(account.ProxyID, expectedProxyID) {
		return false, nil
	}
	r.SetTempUnschedCalls++
	r.lastTempUnschedReason = reason
	account.TempUnschedulableUntil = &until
	account.TempUnschedulableReason = reason
	return true, nil
}

func (r *TokenRefreshAccountRepo) UpdateExtra(ctx context.Context, id int64, updates map[string]any) error {
	r.UpdateExtraCalls++
	r.LastExtraUpdates = maputil.ShallowCopyMap(updates)
	if r.AccountsByID != nil {
		if acc, ok := r.AccountsByID[id]; ok && acc != nil {
			if acc.Extra == nil {
				acc.Extra = make(map[string]any, len(updates))
			}
			for k, v := range updates {
				acc.Extra[k] = v
			}
		}
	}
	return nil
}

func GrokCredentialSnapshotMatchesAccount(account *domain.Account, snapshot domain.GrokCredentialMutationSnapshot) bool {
	return account != nil && account.IsGrokOAuth() && account.IsSchedulable() &&
		domain.InternalGrokCredentialMutationSnapshot(account).CredentialsJSON == snapshot.CredentialsJSON &&
		domain.GrokCredentialProxyIDsEqual(account.ProxyID, snapshot.ProxyID)
}
