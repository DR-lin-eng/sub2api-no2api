//go:build unit

package cnprovider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type modelRoutedBalanceUpstream struct {
	ports.HTTPUpstream
	bodies map[string]string
	urls   []string
}

func (u *modelRoutedBalanceUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.urls = append(u.urls, req.URL.String())
	body, ok := u.bodies[req.URL.String()]
	status := http.StatusOK
	if !ok {
		status, body = http.StatusNotFound, `{"error":"missing"}`
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func TestCommandCodeBalanceUsesOrganizationWallet(t *testing.T) {
	repo := &cnProbeAccountRepo{}
	upstream := &modelRoutedBalanceUpstream{bodies: map[string]string{
		"https://api.commandcode.ai/alpha/whoami":                      `{"user":{"id":"u"},"org":{"id":"org 1"}}`,
		"https://api.commandcode.ai/alpha/billing/credits?orgId=org+1": `{"credits":{"monthlyCredits":"10.5","purchasedCredits":2,"freeCredits":0.25}}`,
	}}
	svc := NewCNProviderBalanceService(repo, nil, upstream, nil)
	account := &domain.Account{ID: 5, Platform: domain.PlatformCommandCode, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}
	result, err := svc.QueryBalanceForAccount(context.Background(), account)
	require.NoError(t, err)
	require.True(t, result.Success, result.Error)
	require.InDelta(t, 12.75, result.Balance, 1e-9)
	require.Equal(t, "USD", result.Currency)
	require.True(t, result.Persisted)
	require.Equal(t, 12.75, repo.updates["command_code_balance"])
}

func TestClineBalanceConvertsMicroCredits(t *testing.T) {
	repo := &cnProbeAccountRepo{}
	upstream := &modelRoutedBalanceUpstream{bodies: map[string]string{
		"https://api.cline.bot/api/v1/users/me":            `{"success":true,"data":{"id":"usr_1"}}`,
		"https://api.cline.bot/api/v1/users/usr_1/balance": `{"success":true,"data":{"balance":12345678}}`,
	}}
	svc := NewCNProviderBalanceService(repo, nil, upstream, nil)
	account := &domain.Account{ID: 6, Platform: domain.PlatformCline, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}
	result, err := svc.QueryBalanceForAccount(context.Background(), account)
	require.NoError(t, err)
	require.True(t, result.Success, result.Error)
	require.InDelta(t, 12.3457, result.Balance, 1e-9)

	upstream.bodies["https://api.cline.bot/api/v1/users/me"] = `{"success":false,"error":"unauthorized"}`
	result, err = svc.QueryBalanceForAccount(context.Background(), account)
	require.NoError(t, err)
	require.False(t, result.Success)
	require.Contains(t, result.Error, "unauthorized")
}

func TestModelRoutedBalanceSkipsCustomRelays(t *testing.T) {
	upstream := &modelRoutedBalanceUpstream{}
	svc := NewCNProviderBalanceService(&cnProbeAccountRepo{}, nil, upstream, nil)
	account := &domain.Account{ID: 7, Platform: domain.PlatformCline, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "k", "base_url": "https://relay.example/api/v1"}}
	_, err := svc.QueryBalanceForAccount(context.Background(), account)
	require.Error(t, err)
	require.Empty(t, upstream.urls)
}
