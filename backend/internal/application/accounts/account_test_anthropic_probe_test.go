//go:build unit

package accounts

import (
	"strings"

	"context"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"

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
	require.NoError(t, (&AccountTestService{}).applyClaudeAccountTestHeaders(req, official, "fixture", "claude-sonnet-4"))
	require.Equal(t, "fixture", req.Header.Get("x-api-key"))
	require.Empty(t, req.Header.Get("Authorization"))
	require.Empty(t, req.Header.Get("anthropic-beta"))
	require.Empty(t, req.Header.Get("User-Agent"))

	relay := &domain.Account{Type: domain.AccountTypeAPIKey, Platform: domain.PlatformAnthropic, Credentials: map[string]any{"base_url": "https://relay.example"}}
	relayReq, _ := http.NewRequest(http.MethodPost, "https://relay.example/v1/messages", nil)
	require.NoError(t, (&AccountTestService{}).applyClaudeAccountTestHeaders(relayReq, relay, "fixture", "claude-sonnet-4"))
	require.NotEmpty(t, relayReq.Header.Get("anthropic-beta"))
	require.Equal(t, claude.DefaultHeaders["User-Agent"], relayReq.Header.Get("User-Agent"))
}

type probeBetaSettings struct {
	gatewaycore.GatewaySettingsReader
	rule appsettings.BetaPolicyRule
}

func (s probeBetaSettings) GetBetaPolicyRuntimeSettings(context.Context) (*appsettings.BetaPolicySettings, error) {
	return &appsettings.BetaPolicySettings{Rules: []appsettings.BetaPolicyRule{s.rule}}, nil
}
func TestAccountProbeAppliesForwardingBetaPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, action, model                string
		block, keep, passthrough, override bool
	}{
		{name: "filter", action: "filter", model: "claude-sonnet-4-6"},
		{name: "block original", action: "block", model: "claude-sonnet-4-6", block: true},
		{name: "no match", action: "block", model: "claude-haiku", keep: true},
		{name: "passthrough", action: "block", model: "claude-sonnet-4-6", keep: true, passthrough: true},
		{name: "explicit override", action: "filter", model: "claude-sonnet-4-6", keep: true, override: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &AccountTestService{settingService: probeBetaSettings{rule: appsettings.BetaPolicyRule{BetaToken: claude.BetaInterleavedThinking, Action: tc.action, Scope: "apikey", ModelWhitelist: []string{"claude-sonnet-*"}, FallbackAction: "pass"}}}
			account := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example", "header_override_enabled": tc.override, "header_overrides": map[string]any{"anthropic-beta": claude.BetaInterleavedThinking}}, Extra: map[string]any{"anthropic_passthrough": tc.passthrough}}
			req, err := http.NewRequest(http.MethodPost, "https://relay.example/v1/messages", nil)
			require.NoError(t, err)
			err = svc.applyClaudeAccountTestHeaders(req, account, "test", tc.model)
			if tc.block {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.keep, strings.Contains(gatewaycore.GetHeaderRaw(req.Header, "anthropic-beta"), claude.BetaInterleavedThinking))
		})
	}
}
