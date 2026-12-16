//go:build unit

package accounts

import (
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/stretchr/testify/require"
)

func TestOfficialAnthropicAPIKeyProbeSelection(t *testing.T) {
	for _, tc := range []struct {
		base string
		want bool
	}{
		{"", true},
		{"https://api.anthropic.com", true},
		{"https://API.ANTHROPIC.COM.", true},
		{"https://api.anthropic.com.attacker.example", false},
		{"https://relay.example", false},
	} {
		require.Equal(t, tc.want, isOfficialAnthropicAPIBaseURL(tc.base), tc.base)
	}

	official := &domain.Account{Type: domain.AccountTypeAPIKey, Platform: domain.PlatformAnthropic, Credentials: map[string]any{"base_url": "https://api.anthropic.com", "api_key": "fixture"}}
	require.True(t, shouldUseStandardAnthropicAPIKeyProbe(official))
	payload, err := createClaudeAccountTestPayload(official, "claude-sonnet-4")
	require.NoError(t, err)
	require.Equal(t, true, payload["stream"])
	require.Equal(t, 128, payload["max_tokens"])
	require.NotContains(t, payload, "system")

	req, err := http.NewRequest(http.MethodPost, "https://api.anthropic.com/v1/messages", nil)
	require.NoError(t, err)
	applyClaudeAccountTestHeaders(req, official, "fixture")
	require.Equal(t, "fixture", req.Header.Get("x-api-key"))
	require.Empty(t, req.Header.Get("Authorization"))
	require.Empty(t, req.Header.Get("anthropic-beta"))
	require.Empty(t, req.Header.Get("User-Agent"))

	relay := &domain.Account{Type: domain.AccountTypeAPIKey, Platform: domain.PlatformAnthropic, Credentials: map[string]any{"base_url": "https://relay.example"}}
	relayReq, _ := http.NewRequest(http.MethodPost, "https://relay.example/v1/messages", nil)
	applyClaudeAccountTestHeaders(relayReq, relay, "fixture")
	require.NotEmpty(t, relayReq.Header.Get("anthropic-beta"))
	require.Equal(t, claude.DefaultHeaders["User-Agent"], relayReq.Header.Get("User-Agent"))
}
