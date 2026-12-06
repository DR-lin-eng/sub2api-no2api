//go:build unit

package service

import (
	"testing"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestTypeSafeBillingProbeAndModelIdentity(t *testing.T) {
	require.True(t, gatewayprotocol.IsUpstreamBillingProbeIdentity(PlatformTypeSafe, AccountTypeAPIKey))
	for _, kind := range []string{AccountTypeOAuth, AccountTypeSetupToken, "future"} {
		require.False(t, gatewayprotocol.IsUpstreamBillingProbeIdentity(PlatformTypeSafe, kind))
	}
	require.True(t, appaccounts.UpstreamBillingProbeTargetIsOfficialAPI("https://api.typesafe.ai/v1"))
	require.False(t, appaccounts.UpstreamBillingProbeTargetIsOfficialAPI("https://typesafe.ai.relay.test/v1"))
	require.False(t, appaccounts.UpstreamBillingProbeTargetIsOfficialAPI("https://relay.test/typesafe.ai"))
	account := &Account{Platform: PlatformTypeSafe, Type: AccountTypeAPIKey}
	require.Equal(t, map[string]string{"jev-latest": "jev-latest"}, account.GetModelMapping())
	require.False(t, account.IsModelSupported("claude-sonnet-4-5"))
	require.True(t, account.IsModelSupported("jev-latest"))
	pricing := appbilling.NewBillingService(&config.Config{}, nil).GetFallbackPricing("jev-latest")
	require.InDelta(t, 0.042/1e6, pricing.InputPricePerToken, 1e-14)
	require.Zero(t, pricing.OutputPricePerToken)
}
