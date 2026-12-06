//go:build unit

package gateway

import (
	"context"
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestHandleGrokAccountUpstreamErrorMultiAgentCapacityBlocksOnlyModel(t *testing.T) {
	repo := &testutil.GrokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{ID: 9120, Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}
	model := "grok-4.20-multi-agent-0309"
	ctx := withGrokTeamRateLimitModel(context.Background(), model)

	svc.handleGrokAccountUpstreamError(
		ctx,
		account,
		http.StatusBadGateway,
		nil,
		[]byte(`{"error":{"message":"engine_overloaded"}}`),
	)

	require.Zero(t, repo.TempUnschedCalls)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	require.True(t, svc.isOpenAIAccountModelRuntimeBlocked(account, model))
	require.False(t, svc.isOpenAIAccountModelRuntimeBlocked(account, "grok-4.5"))
}

func TestHandleGrokAccountUpstreamErrorRegularModelCapacityKeepsExistingPolicy(t *testing.T) {
	repo := &testutil.GrokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{ID: 9121, Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}
	ctx := withGrokTeamRateLimitModel(context.Background(), "grok-4.5")

	svc.handleGrokAccountUpstreamError(
		ctx,
		account,
		http.StatusBadGateway,
		nil,
		[]byte(`{"error":{"message":"engine_overloaded"}}`),
	)

	require.Equal(t, 1, repo.TempUnschedCalls)
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	require.False(t, svc.isOpenAIAccountModelRuntimeBlocked(account, "grok-4.5"))
}

func TestHandleGrokAccountUpstreamErrorPoolModeKeepsCapacityWithPool(t *testing.T) {
	repo := &testutil.GrokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{
		ID: 9122, Platform: domain.PlatformGrok, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"pool_mode": true},
	}
	model := "grok-4.20-multi-agent-0309"

	svc.handleGrokAccountUpstreamError(
		withGrokTeamRateLimitModel(context.Background(), model),
		account,
		http.StatusBadGateway,
		nil,
		[]byte(`{"error":{"message":"engine_overloaded"}}`),
	)

	require.Zero(t, repo.TempUnschedCalls)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	require.False(t, svc.isOpenAIAccountModelRuntimeBlocked(account, model))
}
