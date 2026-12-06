//go:build unit

package gateway

import (
	"context"
	"reflect"
	"time"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

// refreshAPIAccountRepo implements AccountRepository for OAuthRefreshAPI tests.
type refreshAPIAccountRepo struct {
	testutil.MockAccountRepoForGemini
	account                 *domain.Account // returned by GetByID
	getByIDErr              error
	getByIDCalls            int
	getByIDErrAfterCall     int
	getByIDErrAfterCallErr  error
	updateErr               error
	updateCalls             int
	updateCredentialsCalls  int
	successCASCalls         int
	beforeSuccessCAS        func(*refreshAPIAccountRepo)
	lastExpectedCredentials map[string]any
	lastExpectedProxyID     *int64
	openAISuccessCASCalls   int
	openAIPersistCtxErr     error
	openAIPersistDeadline   time.Time
	respectReadContext      bool
}

func (r *refreshAPIAccountRepo) UpdateGrokOAuthCredentialsIfUnchanged(
	_ context.Context,
	id int64,
	expectedCredentials map[string]any,
	expectedProxyID *int64,
	credentials map[string]any,
) (bool, error) {
	r.successCASCalls++
	r.lastExpectedCredentials = maputil.ShallowCopyMap(expectedCredentials)
	if expectedProxyID != nil {
		proxyID := *expectedProxyID
		r.lastExpectedProxyID = &proxyID
	} else {
		r.lastExpectedProxyID = nil
	}
	if r.beforeSuccessCAS != nil {
		r.beforeSuccessCAS(r)
	}
	if r.updateErr != nil {
		return false, r.updateErr
	}
	if r.account == nil || r.account.ID != id || r.account.Platform != domain.PlatformGrok ||
		r.account.Type != domain.AccountTypeOAuth ||
		!reflect.DeepEqual(r.account.Credentials, expectedCredentials) ||
		!reflect.DeepEqual(r.account.ProxyID, expectedProxyID) {
		return false, nil
	}
	r.updateCalls++
	r.updateCredentialsCalls++
	r.account.Credentials = maputil.ShallowCopyMap(credentials)
	return true, nil
}

func (r *refreshAPIAccountRepo) UpdateCredentials(_ context.Context, id int64, credentials map[string]any) error {
	r.updateCalls++
	r.updateCredentialsCalls++
	if r.updateErr != nil {
		return r.updateErr
	}
	if r.account == nil || r.account.ID != id {
		r.account = &domain.Account{ID: id}
	}
	r.account.Credentials = maputil.ShallowCopyMap(credentials)
	return nil
}

func (r *refreshAPIAccountRepo) Update(_ context.Context, _ *domain.Account) error {
	r.updateCalls++
	return r.updateErr
}

func (r *refreshAPIAccountRepo) GetByID(ctx context.Context, _ int64) (*domain.Account, error) {
	if r.respectReadContext && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.getByIDCalls++
	if r.getByIDErrAfterCall > 0 && r.getByIDCalls >= r.getByIDErrAfterCall {
		return nil, r.getByIDErrAfterCallErr
	}
	if r.getByIDErr != nil {
		return nil, r.getByIDErr
	}
	return activeRefreshAPITestAccount(r.account), nil
}

func activeRefreshAPITestAccount(account *domain.Account) *domain.Account {
	if account == nil || account.Status != "" {
		return account
	}
	copy := *account
	copy.Status = domain.StatusActive
	return &copy
}
