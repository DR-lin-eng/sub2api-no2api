package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFrontendAssetOrigins(t *testing.T) {
	for _, raw := range []string{"", "http://cdn.example.com", "https://example.com/assets", "https://example.com//", "https://*.example.com", "https://example.com#", "https://example.com?", "https://example.com:443", "https://a@cdn.example.com", "https://cdn.example.com; script-src *", "https://cdn.example.com%20", "https://127.0.0.1", "https://[::1]", "https://localhost", "https://-abc.example", "https://test-.example", "https://" + strings.Repeat("a", 64) + ".test"} {
		_, err := NormalizeFrontendAssetOrigin(raw)
		require.Error(t, err, raw)
	}
	resetViperWithJWTSecret(t)
	t.Setenv("SERVER_FRONTEND_ASSET_ORIGINS", "https://CDN.example.org/, https://cdn-b.example.com")
	t.Setenv("SERVER_LOCAL_ASSET_KIB_PER_SECOND", "1024")
	t.Setenv("SERVER_LOCAL_ASSET_MAX_INFLIGHT", "48")
	c, err := Load()
	require.NoError(t, err)
	require.Equal(t, []string{"https://cdn.example.org", "https://cdn-b.example.com"}, c.Server.FrontendAssetOrigins)
	require.Equal(t, 1024, c.Server.LocalAssetKiBPerSecond)
	require.Equal(t, 48, c.Server.LocalAssetMaxInflight)
	c.Server.LocalAssetKiBPerSecond = -1
	require.ErrorContains(t, c.Validate(), "local_asset_kib_per_second")
	c.Server.LocalAssetKiBPerSecond = 0
	c.Server.LocalAssetMaxInflight = -1
	require.ErrorContains(t, c.Validate(), "local_asset_max_inflight")
	t.Setenv("SERVER_FRONTEND_ASSET_ORIGINS", "https://1.example.org/path")
	_, err = Load()
	require.ErrorContains(t, err, "frontend_asset_origins")
}
