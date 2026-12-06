package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func cpaTestAccount(serverURL string, concurrency, perCredential int) *domain.Account {
	return &domain.Account{
		ID:          42,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Concurrency: concurrency,
		Credentials: map[string]any{
			scheduler.CPAModeCredentialKey:                     true,
			scheduler.CPAManagementURLCredentialKey:            serverURL,
			scheduler.CPAManagementKeyCredentialKey:            "management-secret",
			scheduler.CPAConcurrencyPerCredentialCredentialKey: perCredential,
		},
	}
}

func TestGatewayNewSelectionResultReleasesAcquiredSlotWhenCPAPoolIsEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"files":[]}`))
	}))
	defer server.Close()

	gateway := &GatewayService{concurrencyService: nilcontract.Normalize[GatewayConcurrency](scheduler.NewConcurrencyService(nil))}
	released := atomic.Bool{}
	selection, err := gateway.newSelectionResult(
		context.Background(),
		nil,
		cpaTestAccount(server.URL, 10, 1),
		true,
		func() { released.Store(true) },
		nil,
	)
	require.ErrorIs(t, err, scheduler.ErrCPAPoolCapacityUnavailable)
	require.Nil(t, selection)
	require.True(t, released.Load())
}

func TestGatewayNewSelectionResultRefreshesWaitPlanConcurrency(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"files":[{"status":"active"},{"status":"active"}]}`))
	}))
	defer server.Close()

	gateway := &GatewayService{concurrencyService: nilcontract.Normalize[GatewayConcurrency](scheduler.NewConcurrencyService(nil))}
	waitPlan := &scheduler.AccountWaitPlan{AccountID: 42, MaxConcurrency: 10, Timeout: time.Second, MaxWaiting: 5}
	selection, err := gateway.newSelectionResult(
		context.Background(),
		nil,
		cpaTestAccount(server.URL, 10, 1),
		false,
		nil,
		waitPlan,
	)
	require.NoError(t, err)
	require.NotNil(t, selection)
	require.Equal(t, 2, selection.Account.Concurrency)
	require.Equal(t, 2, selection.WaitPlan.MaxConcurrency)
	require.Equal(t, 10, waitPlan.MaxConcurrency)
}
