package testutil

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func SimpleModeKeyWindowConfig(enabled bool) *config.Config {
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.SimpleMode.KeyRateLimitEnabled = enabled
	return cfg
}
