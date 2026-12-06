//go:build unit

package antigravity

import (
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestAntigravityInternal500TypedConfig(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.AntigravityInternal500ImageCooldownSeconds = 45
	cfg.Gateway.AntigravityInternal500Tier1Seconds = 120
	cfg.Gateway.AntigravityInternal500Tier2Seconds = 600
	disable := false
	cfg.Gateway.AntigravityInternal500DisableAccount = &disable
	svc := &AntigravityGatewayService{settingService: appsettings.NewSettingService(nil, cfg)}
	require.Equal(t, 45*time.Second, svc.internal500ImageCooldown())
	tier1, tier2, disabled := svc.internal500PenaltyTiers()
	require.Equal(t, 2*time.Minute, tier1)
	require.Equal(t, 10*time.Minute, tier2)
	require.False(t, disabled)
	require.Equal(t, defaultInternal500ImageCooldown, internal500Duration(1<<62, defaultInternal500ImageCooldown))
}
