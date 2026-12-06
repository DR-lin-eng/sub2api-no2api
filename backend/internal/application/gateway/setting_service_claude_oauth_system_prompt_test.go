package gateway

import (
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
)

func resetGatewayForwardingSettingsCacheForTest(t *testing.T) {
	t.Helper()
	appsettings.GatewayForwardingSF.Forget("gateway_forwarding")
	appsettings.GatewayForwardingCache.Store(&appsettings.CachedGatewayForwardingSettings{})
	t.Cleanup(func() {
		appsettings.GatewayForwardingSF.Forget("gateway_forwarding")
		appsettings.GatewayForwardingCache.Store(&appsettings.CachedGatewayForwardingSettings{})
	})
}
