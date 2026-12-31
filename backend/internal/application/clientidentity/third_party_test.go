package clientidentity

import (
	"context"
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type attributionCache struct {
	ports.IdentityCache
	stored *domain.Fingerprint
}

func (c *attributionCache) GetFingerprint(context.Context, int64) (*domain.Fingerprint, error) {
	return c.stored, nil
}
func (c *attributionCache) SetFingerprint(_ context.Context, _ int64, fp *domain.Fingerprint) error {
	c.stored = fp
	return nil
}

func TestThirdPartyClientIsNotAnAccountFingerprint(t *testing.T) {
	const external = "claude-cli/2.9.0 (external, claude-desktop-3p)"
	const regular = "some-sdk/1.2.3 (node)"
	require.False(t, IsAcceptableFingerprintUserAgent(external))
	require.True(t, IsClaudeThirdPartyClient("CLAUDE-DESKTOP-3P"))
	require.False(t, IsClaudeThirdPartyClient("some-sdk/1.2.3 (3p)"))
	cache := &attributionCache{}
	svc := NewIdentityService(cache)
	_, err := svc.GetOrCreateFingerprint(t.Context(), 1, http.Header{"User-Agent": {external}})
	require.NoError(t, err)
	require.Equal(t, GatewayUserAgent, cache.stored.UserAgent)
	original := &domain.Fingerprint{UserAgent: external, ClientID: "old-id"}
	cache.stored = original
	_, err = svc.GetOrCreateFingerprint(t.Context(), 1, nil)
	require.NoError(t, err)
	require.Equal(t, external, original.UserAgent)
	require.Equal(t, GatewayUserAgent, cache.stored.UserAgent)
	require.Equal(t, "old-id", cache.stored.ClientID)
	_, err = svc.GetOrCreateFingerprint(t.Context(), 1, http.Header{"User-Agent": {regular}})
	require.NoError(t, err)
	require.Equal(t, GatewayUserAgent, cache.stored.UserAgent)
	_, err = svc.GetOrCreateFingerprint(t.Context(), 1, http.Header{"User-Agent": {external}})
	require.NoError(t, err)
	require.Equal(t, GatewayUserAgent, cache.stored.UserAgent)
}

func TestOtherClientHeadersNeverPersistAcrossClients(t *testing.T) {
	for _, ua := range []string{"other-sdk/1.2.3", "claude-cli/2.9.0"} {
		old := &domain.Fingerprint{ClientID: "stable", UserAgent: ua, StainlessLang: "python", StainlessPackageVersion: "old", StainlessRuntime: "py"}
		cache := &attributionCache{stored: old}
		svc := NewIdentityService(cache)
		headers := http.Header{"User-Agent": {"claude-cli/2.4.0"}}
		fp, err := svc.GetOrCreateFingerprint(t.Context(), 1, headers)
		require.NoError(t, err)
		require.Equal(t, "stable", fp.ClientID)
		require.Equal(t, "claude-cli/2.4.0", fp.UserAgent)
		require.Equal(t, DefaultFingerprint.StainlessLang, fp.StainlessLang)
		require.Equal(t, DefaultFingerprint.StainlessPackageVersion, fp.StainlessPackageVersion)
		require.Equal(t, "python", old.StainlessLang)
		_, err = svc.GetOrCreateFingerprint(t.Context(), 1, http.Header{"User-Agent": {ua}, "X-Stainless-Lang": {"python"}})
		require.NoError(t, err)
		require.Equal(t, "claude-cli/2.4.0", cache.stored.UserAgent)
	}
}
