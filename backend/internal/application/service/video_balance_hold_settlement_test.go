//go:build unit

package service

import (
	"context"
	"net/http/httptest"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestMultimodalVideoCaptureUsesSnapshotAndOrdinaryQuotaEffects(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("api_key", &APIKey{ID: 7, UserID: 42, Quota: 10, RateLimit5h: 10,
		Group: &Group{Platform: PlatformMultimodal, RateMultiplier: 100}})
	record := &BalanceHoldRecord{HoldKey: "snapshot", UserID: 42, APIKeyID: 7, AccountID: 99,
		DurationSeconds: 8, HoldAmount: 1, BaseAmount: 2, RateMultiplier: .5}
	account := &Account{ID: 99, Type: AccountTypeAPIKey, Extra: map[string]any{"quota_limit": float64(100)}}
	input, err := (newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})).MultimodalVideoCapture(context.Background(), c, account, record, 4, 0)
	require.NoError(t, err)
	require.InDelta(t, .5, input.UsageLog.ActualCost, 1e-8)
	require.InDelta(t, 1, input.UsageLog.TotalCost, 1e-8)
	require.InDelta(t, .5, input.UsageLog.RateMultiplier, 1e-8, "live group changes must not reprice accepted work")
	require.InDelta(t, .5, input.Billing.APIKeyQuotaCost, 1e-8)
	require.InDelta(t, .5, input.Billing.APIKeyRateLimitCost, 1e-8)
	require.InDelta(t, 1, input.Billing.AccountQuotaCost, 1e-8)
	require.Zero(t, input.Billing.BalanceCost, "capture already spends frozen funds")
}

func TestMultimodalVideoCapturePerRequestIgnoresActualDuration(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("api_key", &APIKey{ID: 7, UserID: 42})
	record := &BalanceHoldRecord{HoldKey: "per-request", UserID: 42, APIKeyID: 7, AccountID: 99,
		DurationSeconds: 8, BillingMode: string(BillingModePerRequest), HoldAmount: 1, BaseAmount: 2, RateMultiplier: .5}
	account := &Account{ID: 99, Type: AccountTypeAPIKey}
	input, err := (newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})).MultimodalVideoCapture(context.Background(), c, account, record, 4, 0)
	require.NoError(t, err)
	require.InDelta(t, 1, input.UsageLog.ActualCost, 1e-8)
	require.InDelta(t, 2, input.UsageLog.TotalCost, 1e-8)
	require.NotNil(t, input.UsageLog.BillingMode)
	require.Equal(t, string(BillingModePerRequest), *input.UsageLog.BillingMode)
}

func TestMultimodalVideoCaptureRejectsWrongOwner(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("api_key", &APIKey{ID: 8, UserID: 42})
	_, err := (newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})).MultimodalVideoCapture(context.Background(), c, nil,
		&BalanceHoldRecord{UserID: 42, APIKeyID: 7}, 8, 0)
	require.ErrorIs(t, err, appbilling.ErrBalanceHoldFailed)
}
