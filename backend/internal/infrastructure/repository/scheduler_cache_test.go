package repository

import (
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestSchedulerMetadataThirdPartyVideoProtocol(t *testing.T) {
	account := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"media_protocol": "third_party_video", "base_url": "https://video.example"}}
	slim := buildSchedulerMetadataAccount(account)
	require.True(t, slim.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityThirdPartyVideo))
	require.False(t, slim.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityMultimodalImages))
	require.Empty(t, slim.GetMultimodalBaseURL())
	delete(account.Credentials, "media_protocol")
	legacy := buildSchedulerMetadataAccount(account)
	require.False(t, legacy.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityThirdPartyVideo))
	require.True(t, legacy.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityMultimodalImages))
}

func TestFilterSchedulerCredentialsKeepsSubscriptionPlanType(t *testing.T) {
	filtered := filterSchedulerCredentials(map[string]any{
		"plan_type":     "plus",
		"access_token":  "secret-access-token",
		"refresh_token": "secret-refresh-token",
	})

	require.Equal(t, "plus", filtered["plan_type"])
	require.NotContains(t, filtered, "access_token")
	require.NotContains(t, filtered, "refresh_token")
}

func TestSchedulerMetadataAccountKeepsOpenAISubscriptionIdentity(t *testing.T) {
	account := service.Account{
		ID:       24,
		Platform: service.PlatformOpenAI,
		Type:     service.AccountTypeOAuth,
		Credentials: map[string]any{
			"plan_type":    "plus",
			"access_token": "secret-access-token",
		},
	}

	metadata := buildSchedulerMetadataAccount(account)

	require.True(t, metadata.IsOpenAIChatGPTSubscription())
	require.Empty(t, metadata.GetCredential("access_token"))
}

func TestSchedulerMetadataAccountProjectsUpstreamBillingProbe(t *testing.T) {
	lastError := strings.Repeat("upstream diagnostic ", 512)
	probe := map[string]any{
		"status": "ok",
		"data": map[string]any{
			"billing_scope":             "token",
			"resolved_rate_multiplier":  0.03,
			"peak_rate_enabled":         true,
			"peak_start":                "09:00",
			"peak_end":                  "18:00",
			"peak_rate_multiplier":      2.0,
			"timezone":                  "Asia/Shanghai",
			"effective_rate_multiplier": 0.03,
			"remote_diagnostic":         lastError,
		},
		"received_at":   "2026-07-13T10:00:00Z",
		"fresh_until":   "2026-07-13T11:00:00Z",
		"next_probe_at": "2026-07-13T10:30:00Z",
		"http_status":   502,
		"last_error":    lastError,
	}
	account := service.Account{
		ID: 42,
		Extra: map[string]any{
			"upstream_billing_probe": probe,
			"unused_large_field":     "drop-me",
		},
	}

	metadata := buildSchedulerMetadataAccount(account)
	fullPayload, metaPayload, err := marshalSchedulerCacheAccount(account)
	require.NoError(t, err)

	filtered, ok := metadata.Extra["upstream_billing_probe"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "ok", filtered["status"])
	require.Equal(t, "2026-07-13T10:00:00Z", filtered["received_at"])
	require.Equal(t, "2026-07-13T11:00:00Z", filtered["fresh_until"])
	require.Equal(t, "2026-07-13T10:30:00Z", filtered["next_probe_at"])
	require.NotContains(t, filtered, "http_status")
	require.NotContains(t, filtered, "last_error")
	filteredData, ok := filtered["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "token", filteredData["billing_scope"])
	require.Equal(t, 0.03, filteredData["resolved_rate_multiplier"])
	require.Equal(t, true, filteredData["peak_rate_enabled"])
	require.Equal(t, "09:00", filteredData["peak_start"])
	require.Equal(t, "18:00", filteredData["peak_end"])
	require.Equal(t, 2.0, filteredData["peak_rate_multiplier"])
	require.Equal(t, "Asia/Shanghai", filteredData["timezone"])
	require.NotContains(t, filteredData, "effective_rate_multiplier")
	require.NotContains(t, filteredData, "remote_diagnostic")
	require.NotContains(t, metadata.Extra, "unused_large_field")
	require.Contains(t, string(fullPayload), lastError)
	require.NotContains(t, string(metaPayload), "last_error")
	require.Less(t, len(metaPayload)*4, len(fullPayload))
}

func TestSchedulerMetadataAccountDropsInvalidUpstreamBillingProbe(t *testing.T) {
	for _, probe := range []any{
		"invalid",
		map[string]any{},
		map[string]any{"status": ""},
	} {
		metadata := buildSchedulerMetadataAccount(service.Account{
			Extra: map[string]any{service.UpstreamBillingProbeExtraKey: probe},
		})

		require.NotContains(t, metadata.Extra, service.UpstreamBillingProbeExtraKey)
	}
}

func TestSchedulerMetadataVideoReadEligibility(t *testing.T) {
	a := domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "secret", "chatgpt_account_id": "account"}, Extra: map[string]any{"openai": map[string]any{"codex_video_read_bridge_enabled": true}}}
	projected := buildSchedulerMetadataAccount(a)
	require.NotContains(t, projected.Credentials, "chatgpt_account_id")
	require.NotContains(t, projected.Credentials, "access_token")
	require.True(t, projected.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityCodexVideoRead))
	require.True(t, *projected.CodexVideoReadBridgeOverride())
	a.Extra[domain.CodexVideoReadBridgeExtraKey] = false
	projected = buildSchedulerMetadataAccount(a)
	require.False(t, projected.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityCodexVideoRead))
	delete(a.Credentials, "chatgpt_account_id")
	delete(a.Extra, domain.CodexVideoReadBridgeExtraKey)
	projected = buildSchedulerMetadataAccount(a)
	require.False(t, projected.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityCodexVideoRead))
}

func TestSchedulerMetadataVideoReadAPIKey(t *testing.T) {
	a := domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "private", "openai_capabilities": []string{"chat_completions"}}}
	for _, tc := range []struct {
		name  string
		extra map[string]any
		want  bool
	}{
		{"absent", nil, false},
		{"off", map[string]any{"codex_video_read_bridge": false}, false},
		{"opt in", map[string]any{"codex_video_read_bridge": true}, true},
		{"legacy", map[string]any{"openai": map[string]any{"codex_video_read_bridge_enabled": true}}, true},
		{"clear", map[string]any{"codex_video_read_bridge": nil, "codex_video_read_bridge_enabled": true}, false},
		{"forced chat", map[string]any{"codex_video_read_bridge": true, "openai_responses_mode": "force_chat_completions"}, false},
		{"probe", map[string]any{"codex_video_read_bridge": true, "openai_responses_supported": false}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.Extra = tc.extra
			full, metadata, err := marshalSchedulerCacheAccount(a)
			require.NoError(t, err)
			snapshot, err := decodeCachedAccount(metadata)
			require.NoError(t, err)
			hydrated, err := decodeCachedAccount(full)
			require.NoError(t, err)
			require.Equal(t, "private", hydrated.GetOpenAIApiKey())
			require.NotContains(t, snapshot.Extra, "api_key")
			require.NotContains(t, snapshot.Extra, domain.VideoReadPrincipalPresentKey)
			for _, acc := range []*domain.Account{&a, snapshot, hydrated} {
				require.Equal(t, tc.want, acc.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityCodexVideoRead))
			}
		})
	}
	a.Extra = map[string]any{"codex_video_read_bridge": true}
	a.Credentials["openai_capabilities"] = []string{"embeddings"}
	snapshot := buildSchedulerMetadataAccount(a)
	require.False(t, snapshot.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityCodexVideoRead))
}
