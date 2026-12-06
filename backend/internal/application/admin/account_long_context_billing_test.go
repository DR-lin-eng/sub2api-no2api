//go:build unit

package admin

import (
	"context"
	"net/http"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/stretchr/testify/require"
)

type longContextBillingRepoStub struct {
	accountRepoStub
	account          *domain.Account
	accounts         []*domain.Account
	createdAccount   *domain.Account
	updateExtraCalls int
	bulkUpdateCalls  int
}

func (r *longContextBillingRepoStub) Create(_ context.Context, account *domain.Account) error {
	account.ID = 1
	r.account = account
	r.createdAccount = account
	return nil
}

func (r *longContextBillingRepoStub) GetByID(_ context.Context, _ int64) (*domain.Account, error) {
	return r.account, nil
}

func (r *longContextBillingRepoStub) GetByIDs(_ context.Context, _ []int64) ([]*domain.Account, error) {
	if r.accounts != nil {
		return r.accounts, nil
	}
	if r.account == nil {
		return nil, nil
	}
	return []*domain.Account{r.account}, nil
}

func (r *longContextBillingRepoStub) Update(_ context.Context, account *domain.Account) error {
	r.account = account
	return nil
}

func (r *longContextBillingRepoStub) UpdateExtra(_ context.Context, _ int64, _ map[string]any) error {
	r.updateExtraCalls++
	return nil
}

func (r *longContextBillingRepoStub) BulkUpdate(_ context.Context, _ []int64, _ domain.AccountBulkUpdate) (int64, error) {
	r.bulkUpdateCalls++
	return 1, nil
}

func TestAdminServiceCreateAccountDefaultsOpenAILongContextBillingDisabled(t *testing.T) {
	repo := &longContextBillingRepoStub{}
	svc := &adminServiceImpl{accountRepo: repo}

	account, err := svc.CreateAccount(context.Background(), &CreateAccountInput{
		Name:                 "openai-account",
		Platform:             domain.PlatformOpenAI,
		Type:                 domain.AccountTypeAPIKey,
		Credentials:          map[string]any{"api_key": "test"},
		SkipDefaultGroupBind: true,
	})

	require.NoError(t, err)
	require.Same(t, account, repo.createdAccount)
	require.Equal(t, false, account.Extra[domain.OpenAILongContextBillingEnabledKey])
}

func TestAdminServiceCreateAccountRejectsMalformedOpenAILongContextBillingValue(t *testing.T) {
	repo := &longContextBillingRepoStub{}
	svc := &adminServiceImpl{accountRepo: repo}

	account, err := svc.CreateAccount(context.Background(), &CreateAccountInput{
		Platform: domain.PlatformOpenAI,
		Extra:    map[string]any{domain.OpenAILongContextBillingEnabledKey: "false"},
	})

	require.Nil(t, account)
	require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
	require.Nil(t, repo.createdAccount)
}

func TestAdminServiceUpdateAccountPreservesOpenAILongContextBillingOptOutWhenOmitted(t *testing.T) {
	repo := &longContextBillingRepoStub{account: &domain.Account{
		ID:       1,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra:    map[string]any{domain.OpenAILongContextBillingEnabledKey: false},
	}}
	svc := &adminServiceImpl{accountRepo: repo}

	account, err := svc.UpdateAccount(context.Background(), 1, &UpdateAccountInput{Extra: map[string]any{}})

	require.NoError(t, err)
	require.Equal(t, false, account.Extra[domain.OpenAILongContextBillingEnabledKey])
}

func TestAdminServiceUpdateAccountAllowsExplicitCodexImportOptIn(t *testing.T) {
	repo := &longContextBillingRepoStub{account: &domain.Account{
		ID:          1,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Credentials: map[string]any{"access_token": "old-token"},
		Extra: map[string]any{
			domain.OpenAILongContextBillingEnabledKey: false,
			"import_source": "codex_session",
		},
	}}
	svc := &adminServiceImpl{accountRepo: repo}

	account, err := svc.UpdateAccount(context.Background(), 1, &UpdateAccountInput{
		Credentials: map[string]any{"access_token": "new-token"},
		Extra: map[string]any{
			domain.OpenAILongContextBillingEnabledKey: true,
			"import_source": "codex_session",
		},
	})

	require.NoError(t, err)
	require.Equal(t, true, account.Extra[domain.OpenAILongContextBillingEnabledKey])
}

func TestAdminServiceUpdateAccountPreservesTLSFingerprintSettings(t *testing.T) {
	repo := &longContextBillingRepoStub{account: &domain.Account{
		ID:       1,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra:    map[string]any{domain.TLSFingerprintEnabledExtraKey: false},
	}}
	svc := &adminServiceImpl{accountRepo: repo}

	updated, err := svc.UpdateAccount(context.Background(), 1, &UpdateAccountInput{Extra: map[string]any{
		domain.TLSFingerprintEnabledExtraKey:   true,
		domain.TLSFingerprintProfileIDExtraKey: int64(-1),
	}})

	require.NoError(t, err)
	require.True(t, updated.IsTLSFingerprintEnabled())
	require.Equal(t, int64(-1), updated.GetTLSFingerprintProfileID())
}

func TestAdminServiceUpdateAccountAllowsExplicitOptInOutsideCodexImport(t *testing.T) {
	repo := &longContextBillingRepoStub{account: &domain.Account{
		ID:       1,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra: map[string]any{
			domain.OpenAILongContextBillingEnabledKey: false,
			"import_source": "codex_session",
		},
	}}
	svc := &adminServiceImpl{accountRepo: repo}

	account, err := svc.UpdateAccount(context.Background(), 1, &UpdateAccountInput{Extra: map[string]any{
		domain.OpenAILongContextBillingEnabledKey: true,
		"import_source": "codex_session",
	}})

	require.NoError(t, err)
	require.Equal(t, true, account.Extra[domain.OpenAILongContextBillingEnabledKey])
}

func TestAdminServiceUpdateAccountRejectsMalformedOpenAILongContextBillingValue(t *testing.T) {
	repo := &longContextBillingRepoStub{account: &domain.Account{ID: 1, Platform: domain.PlatformOpenAI}}
	svc := &adminServiceImpl{accountRepo: repo}

	account, err := svc.UpdateAccount(context.Background(), 1, &UpdateAccountInput{Extra: map[string]any{
		domain.OpenAILongContextBillingEnabledKey: 1,
	}})

	require.Nil(t, account)
	require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
}

func TestAdminServiceUpdateAccountExtraRejectsMalformedOpenAILongContextBillingValue(t *testing.T) {
	repo := &longContextBillingRepoStub{account: &domain.Account{ID: 1, Platform: domain.PlatformOpenAI}}
	svc := &adminServiceImpl{accountRepo: repo}

	err := svc.UpdateAccountExtra(context.Background(), 1, map[string]any{
		domain.OpenAILongContextBillingEnabledKey: "true",
	})

	require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
	require.Zero(t, repo.updateExtraCalls)
}

func TestAdminServiceUpdateAccountExtraAllowsProviderOwnedValueForNonOpenAIAccount(t *testing.T) {
	repo := &longContextBillingRepoStub{account: &domain.Account{ID: 1, Platform: domain.PlatformAnthropic}}
	svc := &adminServiceImpl{accountRepo: repo}

	err := svc.UpdateAccountExtra(context.Background(), 1, map[string]any{
		domain.OpenAILongContextBillingEnabledKey: "provider-owned",
	})

	require.NoError(t, err)
	require.Equal(t, 1, repo.updateExtraCalls)
}

func TestAdminServiceBulkUpdateAccountsRejectsMalformedOpenAILongContextBillingValue(t *testing.T) {
	repo := &longContextBillingRepoStub{account: &domain.Account{ID: 1, Platform: domain.PlatformOpenAI}}
	svc := &adminServiceImpl{accountRepo: repo}

	result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{1},
		Extra:      map[string]any{domain.OpenAILongContextBillingEnabledKey: []bool{true}},
	})

	require.Nil(t, result)
	require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
	require.Zero(t, repo.bulkUpdateCalls)
}

func TestAdminServiceBulkUpdateAccountsAllowsProviderOwnedValueForNonOpenAIAccounts(t *testing.T) {
	repo := &longContextBillingRepoStub{account: &domain.Account{ID: 1, Platform: domain.PlatformGrok}}
	svc := &adminServiceImpl{accountRepo: repo}

	result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{1},
		Extra:      map[string]any{domain.OpenAILongContextBillingEnabledKey: []string{"provider-owned"}},
	})

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, 1, repo.bulkUpdateCalls)
}

func TestAdminServiceBulkUpdateAccountsRejectsMalformedValueForMixedTargetsIncludingOpenAI(t *testing.T) {
	repo := &longContextBillingRepoStub{accounts: []*domain.Account{
		{ID: 1, Platform: domain.PlatformGrok},
		{ID: 2, Platform: domain.PlatformOpenAI},
	}}
	svc := &adminServiceImpl{accountRepo: repo}

	result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{1, 2},
		Extra:      map[string]any{domain.OpenAILongContextBillingEnabledKey: "malformed"},
	})

	require.Nil(t, result)
	require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
	require.Zero(t, repo.bulkUpdateCalls)
}
