package config

import (
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestFrontendURLAllowlistNormalizationAndOrigins(t *testing.T) {
	got, err := NormalizeFrontendURLAllowlist([]string{
		" https://Mirror.Example.com/ ",
		"https://Mirror.Example.com",
		"https://alt.example.com:8443/portal/",
		"http://[::1]:3000/",
	})
	require.NoError(t, err)
	require.Equal(t, []string{
		"https://Mirror.Example.com",
		"https://alt.example.com:8443/portal",
		"http://[::1]:3000",
	}, got)
	require.Equal(t, "https://mirror.example.com", NormalizeFrontendOrigin("HTTPS://MIRROR.EXAMPLE.COM:443", true))
	require.Equal(t, "https://mirror.example.com", NormalizeFrontendOrigin("https://Mirror.Example.com/app", false))
	for _, invalid := range []string{
		"", " ", "/relative", "ftp://mirror.example.com", "https://", "https://:443",
		"https://mirror.example.com:", "https://mirror.example.com:99999", "https://*.example.com",
		"https://user:pass@mirror.example.com", "https://mirror.example.com?x=1",
		"https://mirror.example.com?", "https://mirror.example.com#part", "https://mirror.example.com#",
	} {
		_, err := NormalizeFrontendURLAllowlist([]string{invalid})
		require.Error(t, err, invalid)
	}
	require.Empty(t, NormalizeFrontendOrigin("https://mirror.example.com/app", true))
	require.Empty(t, NormalizeFrontendOrigin("https://mirror.example.com?", true))
}

func TestFrontendURLAllowlistEnvironment(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("SERVER_FRONTEND_URL_ALLOWLIST", " https://one.example.com/ , https://two.example.com/app ")
	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, []string{"https://one.example.com", "https://two.example.com/app"}, cfg.Server.FrontendURLAllowlist)

	t.Setenv("SERVER_FRONTEND_URL_ALLOWLIST", "https://bad.example.com?x=1")
	_, err = Load()
	require.ErrorContains(t, err, "frontend_url_allowlist")
	resetViperWithJWTSecret(t)
	viper.Set("server.frontend_url_allowlist", []string{"https://yaml.example.com"})
	t.Setenv("SERVER_FRONTEND_URL_ALLOWLIST", "")
	cfg, err = Load()
	require.NoError(t, err)
	require.Empty(t, cfg.Server.FrontendURLAllowlist)
}
