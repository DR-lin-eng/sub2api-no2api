package service

import (
	"math"
	"testing"

	appgroups "github.com/DR-lin-eng/sub2api-no2api/internal/application/groups"
	"github.com/stretchr/testify/require"
)

func TestProfitControlConfigValidationAndNormalization(t *testing.T) {
	supported := []string{PlatformOpenAI, PlatformAnthropic, PlatformGemini, PlatformGrok, PlatformAntigravity}
	for _, platform := range supported {
		require.NoError(t, appgroups.ValidateProfitControlConfig(platform, true, 0.3, 0.05))
		enabled, margin, buffer := appgroups.NormalizeProfitControlConfig(platform, true, 0.3, 0.05)
		require.True(t, enabled)
		require.InDelta(t, 0.3, margin, 1e-12)
		require.InDelta(t, 0.05, buffer, 1e-12)
	}

	require.Error(t, appgroups.ValidateProfitControlConfig(PlatformComposite, true, 0.3, 0.05))
	require.Error(t, appgroups.ValidateProfitControlConfig(PlatformOpenAI, true, math.NaN(), 0))
	require.Error(t, appgroups.ValidateProfitControlConfig(PlatformOpenAI, true, 0.6, 0.4))
	require.NoError(t, appgroups.ValidateProfitControlConfig(PlatformComposite, false, math.NaN(), math.Inf(1)))

	enabled, margin, buffer := appgroups.NormalizeProfitControlConfig(PlatformComposite, true, 0.3, 0.05)
	require.False(t, enabled)
	require.Zero(t, margin)
	require.Zero(t, buffer)

	enabled, margin, buffer = appgroups.NormalizeProfitControlConfig(PlatformOpenAI, false, -1, math.Inf(1))
	require.False(t, enabled)
	require.Zero(t, margin)
	require.Zero(t, buffer)
}
