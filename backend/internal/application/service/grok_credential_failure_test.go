//go:build unit

package service

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGrokCredentialRuntimeRollbackOwnership(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(734)
	t.Run("later extending block survives", func(t *testing.T) {
		svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})
		until := time.Now().Add(time.Minute)
		rollbackFirst := svc.BlockGrokCredentialRuntime(account, until, "first")

		secondInstalled := make(chan struct{})
		go func() {
			svc.BlockAccountScheduling(account, until.Add(time.Minute), "independent")
			close(secondInstalled)
		}()
		<-secondInstalled
		rollbackFirst()

		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account),
			"rollback owned by the first invocation must not remove a later extending block")
	})

	t.Run("independent shorter block steals rollback ownership", func(t *testing.T) {
		svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})
		until := time.Now().Add(2 * time.Minute)
		rollbackFirst := svc.BlockGrokCredentialRuntime(account, until, "first")
		svc.BlockAccountScheduling(account, until.Add(-time.Minute), "shorter-no-op")

		rollbackFirst()

		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})

	t.Run("serialized tentative rollbacks leave no block", func(t *testing.T) {
		svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})
		for i := 0; i < 2; i++ {
			mu := svc.GrokCredentialMutationLock(account.ID)
			require.NoError(t, mu.Lock(context.Background()))
			rollback := svc.BlockGrokCredentialRuntime(account, time.Now().Add(time.Minute), "tentative")
			rollback()
			mu.Unlock()
		}
		require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})
}

func TestGetRequestCredentialAPIKeyBypassesOAuthFailureMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	account := &Account{
		ID:       705,
		Platform: PlatformGrok,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "third-party-key",
			"base_url": "https://grok.example.test/v1",
		},
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})

	token, kind, err := svc.InternalGetRequestCredential(context.Background(), c, account)
	require.NoError(t, err)
	require.Equal(t, "third-party-key", token)
	require.Equal(t, "apikey", kind)
	_, hasEvents := c.Get(OpsUpstreamErrorsKey)
	require.False(t, hasEvents)
}
