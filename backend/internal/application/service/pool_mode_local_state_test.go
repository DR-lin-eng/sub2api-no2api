//go:build unit

package service

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

var poolModeModelNotFoundBody = []byte(`{"error":{"code":"model_not_found","message":"model not found"}}`)

func TestRateLimitService_HandleUpstreamModelNotFound_PoolModeFailsOverWithoutModelRateLimit(t *testing.T) {
	repo := &modelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := openAIModelNotFoundTempAccount()
	account.Credentials = map[string]any{"pool_mode": true}

	require.True(t, svc.HandleUpstreamModelNotFound(context.Background(), account, "gpt-5.4", http.StatusNotFound, poolModeModelNotFoundBody))
	require.Zero(t, repo.tempCalls)
	require.Empty(t, repo.modelRateLimitCalls)
}

func TestRateLimitService_HandleUpstreamModelNotFound_PoolModeHonorsExplicitTempUnschedRule(t *testing.T) {
	repo := &modelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := openAIModelNotFoundTempAccount()
	account.Credentials["pool_mode"] = true

	require.True(t, svc.HandleUpstreamModelNotFound(context.Background(), account, "gpt-5.4", http.StatusNotFound, poolModeModelNotFoundBody))
	for _, call := range repo.modelRateLimitCalls {
		require.NotEqual(t, upstreamModelNotFoundReason, call.reason, "the default cooldown must not be written")
	}
	require.NotZero(t, repo.tempCalls+len(repo.modelRateLimitCalls), "an admin-configured rule still applies in pool mode")
}

func TestRateLimitService_HandleUpstreamModelNotFound_PoolModeCustomCodesUseModelRateLimit(t *testing.T) {
	repo := &modelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := openAIModelNotFoundTempAccount()
	account.Credentials["pool_mode"] = true
	account.Credentials["custom_error_codes_enabled"] = true
	account.Credentials["custom_error_codes"] = []any{float64(http.StatusNotFound)}

	require.True(t, svc.HandleUpstreamModelNotFound(context.Background(), account, "gpt-5.4", http.StatusNotFound, poolModeModelNotFoundBody))
	require.Len(t, repo.modelRateLimitCalls, 1)
	require.Equal(t, upstreamModelNotFoundReason, repo.modelRateLimitCalls[0].reason)
}

func openAITransportPoolModeAccount(id int64) *Account {
	return &Account{ID: id, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"pool_mode": true}}
}

func TestHandleOpenAIUpstreamTransportError_PoolModeReachabilityFailsOverWithoutCooldown(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	svc := &OpenAIGatewayService{accountRepo: repo, cfg: &config.Config{}}
	account := openAITransportPoolModeAccount(8542)
	c, _ := newOpenAITransportErrTestContext()
	transportErr := &url.Error{Op: "Post", URL: "https://pool.example.test/v1/responses", Err: &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}}

	var failover *UpstreamFailoverError
	require.ErrorAs(t, svc.handleOpenAIUpstreamTransportError(context.Background(), c, account, transportErr, false), &failover)
	require.Empty(t, repo.tempUnschedCalls)
	require.Nil(t, account.TempUnschedulableUntil)
	require.False(t, svc.isOpenAIAccountRuntimeBlocked(account))
}

func TestHandleOpenAIUpstreamTransportError_PoolModeProxyAuthStillCoolsDown(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	svc := &OpenAIGatewayService{accountRepo: repo, cfg: &config.Config{}}
	account := openAITransportPoolModeAccount(8543)
	c, _ := newOpenAITransportErrTestContext()

	var failover *UpstreamFailoverError
	require.ErrorAs(t, svc.handleOpenAIUpstreamTransportError(context.Background(), c, account,
		errors.New(`Post "https://pool.example.test/v1/responses": socks connect tcp 10.0.0.1:1080->pool.example.test:443: username/password authentication failed`), false), &failover)
	require.Len(t, repo.tempUnschedCalls, 1)
	require.True(t, svc.isOpenAIAccountRuntimeBlocked(account))
}
