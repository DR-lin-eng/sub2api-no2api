//go:build unit

package gateway

import (
	"context"
	"errors"
	"net"
	"net/url"
	"syscall"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func openAITransportPoolModeAccount(id int64) *domain.Account {
	return &domain.Account{ID: id, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Credentials: map[string]any{"pool_mode": true}}
}

func TestHandleOpenAIUpstreamTransportError_PoolModeReachabilityFailsOverWithoutCooldown(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	svc := &OpenAIGatewayService{accountRepo: repo, cfg: &config.Config{}}
	account := openAITransportPoolModeAccount(8542)
	c, _ := newOpenAITransportErrTestContext()
	transportErr := &url.Error{Op: "Post", URL: "https://pool.example.test/v1/responses", Err: &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}}

	var failover *domain.UpstreamFailoverError
	require.ErrorAs(t, svc.handleOpenAIUpstreamTransportError(context.Background(), c, account, transportErr, false), &failover)
	require.Empty(t, repo.tempUnschedCalls)
	require.Nil(t, account.TempUnschedulableUntil)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestHandleOpenAIUpstreamTransportError_PoolModeProxyAuthStillCoolsDown(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	svc := &OpenAIGatewayService{accountRepo: repo, cfg: &config.Config{}}
	account := openAITransportPoolModeAccount(8543)
	c, _ := newOpenAITransportErrTestContext()

	var failover *domain.UpstreamFailoverError
	require.ErrorAs(t, svc.handleOpenAIUpstreamTransportError(context.Background(), c, account,
		errors.New(`Post "https://pool.example.test/v1/responses": socks connect tcp 10.0.0.1:1080->pool.example.test:443: username/password authentication failed`), false), &failover)
	require.Len(t, repo.tempUnschedCalls, 1)
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}
