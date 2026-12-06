//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func oauth401AutoDeleteSettingService(t *testing.T, enabled bool) *appsettings.SettingService {
	t.Helper()
	repo := testutil.NewSettingRepositoryStub()
	payload, err := json.Marshal(domain.OAuth401CleanupSettings{Enabled: enabled})
	require.NoError(t, err)
	repo.Data[domain.SettingKeyOAuth401CleanupSettings] = string(payload)
	return appsettings.NewSettingService(repo, &config.Config{})
}

func TestOpenAIGatewayService_OAuth401AutoDeleteCASMissDoesNotBlockReauthorizedAccount(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{DeleteApplied: false}
	rateLimits := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	rateLimits.SetSettingService(oauth401AutoDeleteSettingService(t, true))
	gateway := &OpenAIGatewayService{accountRepo: repo, rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateLimits)}
	rateLimits.SetAccountRuntimeBlocker(gateway)
	account := &domain.Account{
		ID:          908,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"refresh_token": "stale"},
	}

	shouldDisable := gateway.handleOpenAIAccountUpstreamError(
		context.Background(),
		account,
		http.StatusUnauthorized,
		http.Header{},
		[]byte("unauthorized"),
	)

	require.True(t, shouldDisable, "the request must still fail over")
	require.Equal(t, 1, repo.DeleteCalls)
	require.False(t, gateway.IsOpenAIAccountRuntimeBlocked(account), "new credentials must not inherit a stale request's runtime block")
	require.True(t, account.Schedulable)
}

func TestOpenAIGatewayService_OAuth401AutoDeleteKeepsDedicatedDeleteBlock(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{DeleteIDs: []int64{909}, DeleteApplied: true}
	rateLimits := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	rateLimits.SetSettingService(oauth401AutoDeleteSettingService(t, true))
	gateway := &OpenAIGatewayService{accountRepo: repo, rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateLimits)}
	rateLimits.SetAccountRuntimeBlocker(gateway)
	account := &domain.Account{
		ID:          909,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"refresh_token": "revoked"},
	}

	shouldDisable := gateway.handleOpenAIAccountUpstreamError(
		context.Background(),
		account,
		http.StatusUnauthorized,
		http.Header{},
		[]byte("unauthorized"),
	)

	require.True(t, shouldDisable)
	require.True(t, gateway.IsOpenAIAccountRuntimeBlocked(account))
	reason, ok := gateway.openaiAccountRuntimeBlockReason.Load(account.ID)
	require.True(t, ok)
	require.Equal(t, "oauth_401_deleted", reason, "generic upstream handling must not overwrite the deletion block")
}

func TestOpenAIGatewayService_GrokOAuth401UsesGatewayAutoDeletePolicy(t *testing.T) {
	repo := &testutil.InsufficientBalanceAccountRepoStub{}
	repo.DeleteIDs = []int64{904}
	repo.DeleteApplied = true
	rateLimits := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	rateLimits.SetSettingService(oauth401AutoDeleteSettingService(t, true))
	gateway := &OpenAIGatewayService{accountRepo: repo, rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateLimits)}
	account := &domain.Account{
		ID:          904,
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"refresh_token": "rt-904"},
		Extra:       map[string]any{domain.AutoDisableOnUpstreamInsufficientBalanceExtraKey: true},
	}

	gateway.handleGrokAccountUpstreamError(
		context.Background(),
		account,
		http.StatusUnauthorized,
		http.Header{},
		[]byte(`{"error":{"type":"billing_error","message":"insufficient balance"}}`),
	)

	require.Equal(t, 1, repo.DeleteCalls)
	require.Zero(t, repo.TempCalls)
	require.Zero(t, repo.SetSchedulableCalls, "Grok HTTP 401 policy must take precedence over response-body classification")
}
