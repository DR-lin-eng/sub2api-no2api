//go:build unit

package accounts

import (
	"fmt"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestAccountTestServiceConfiguredHTTPBaseURL(t *testing.T) {
	for _, allowlistEnabled := range []bool{false, true} {
		for _, legacyHTTPFlag := range []bool{false, true} {
			cfg := &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{
				Enabled: allowlistEnabled, AllowInsecureHTTP: legacyHTTPFlag, UpstreamHosts: []string{"upstream.example.com"},
			}}}
			t.Run(fmt.Sprintf("allowlist=%t/legacyHTTP=%t", allowlistEnabled, legacyHTTPFlag), func(t *testing.T) {
				svc := NewAccountTestService(nil, nil, nil, nil, nil, nil, cfg, nil)
				baseURL, err := svc.validateUpstreamBaseURL("http://upstream.example.com/v1/")
				require.NoError(t, err)
				require.Equal(t, "http://upstream.example.com/v1", baseURL)
			})
		}
	}
}
