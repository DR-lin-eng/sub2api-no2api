//go:build unit

package accounts

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func rawChatCompletionsTestConfig() *config.Config {
	return &config.Config{
		Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{
				Enabled:           false,
				AllowInsecureHTTP: true,
			},
		},
	}
}
