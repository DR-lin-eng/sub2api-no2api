//go:build unit

package gateway

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/channelmonitor"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestUpstreamSyncAllowedToolsPreserved(t *testing.T) {
	body := map[string]any{"tool_choice": map[string]any{"type": "allowed_tools", "mode": "required", "tools": []any{map[string]any{"type": "function", "name": "lookup"}}}}
	require.False(t, normalizeCodexToolChoice(body))
	require.Equal(t, "allowed_tools", body["tool_choice"].(map[string]any)["type"])
}

func TestUpstreamSyncThinkingBindingBeta(t *testing.T) {
	body := []byte(`{"thinking":{"type":"adaptive","block_binding":"none"},"messages":[]}`)
	for _, header := range []string{"", claude.BetaThinkingBindingControls} {
		got, changed := gatewayprotocol.SanitizeAnthropicBodyForBetaTokens(body, header)
		require.Equal(t, header == "", changed)
		require.Equal(t, header != "", gjson.GetBytes(got, "thinking.block_binding").Exists())
		require.Equal(t, "adaptive", gjson.GetBytes(got, "thinking.type").String())
	}
}

func TestUpstreamSyncGeminiProbeRole(t *testing.T) {
	body, err := channelmonitor.ProviderAdapters[domain.PlatformGemini].BuildBody("gemini-3.7-flash", "hello")
	require.NoError(t, err)
	require.Equal(t, "user", gjson.GetBytes(body, "contents.0.role").String())
}

func TestUpstreamSyncGeminiPriceAliases(t *testing.T) {
	for _, base := range []string{"gemini-3.6-flash", "gemini-3.7-flash", "gemini-3.8-flash"} {
		for _, tier := range []string{"high", "low", "medium", "tiered"} {
			require.Equal(t, base, appbilling.NormalizeGeminiThinkingTierAlias(base+"-"+tier))
		}
	}
	require.Equal(t, "gemini-9-flash-high", appbilling.NormalizeGeminiThinkingTierAlias("gemini-9-flash-high"))
}

func TestUpstreamSyncFableCreditsRemainModelScoped(t *testing.T) {
	for _, sharedWindow := range []bool{false, true} {
		repo := &testutil.AnthropicWindowLimitRepo{}
		service := appscheduler.NewRateLimitService(repo, nil, nil, nil, nil)
		reset := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
		headers := http.Header{}
		headers.Set("anthropic-ratelimit-unified-reset", reset)
		if sharedWindow {
			headers.Set("anthropic-ratelimit-unified-5h-status", "rejected")
			headers.Set("anthropic-ratelimit-unified-5h-utilization", "1")
			headers.Set("anthropic-ratelimit-unified-5h-reset", reset)
		}
		service.HandleUpstreamError(context.Background(), &domain.Account{ID: 42, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth},
			429, headers, []byte(`{"error":{"details":{"error_code":"credits_required","model":"claude-fable-5-1"}}}`))
		require.Equal(t, 1, repo.ModelRateLimitCalls)
		require.Equal(t, domain.AnthropicFableRateLimitKey, repo.LastModelRateLimitScope)
		if sharedWindow {
			require.Equal(t, 1, repo.RateLimitCalls)
		} else {
			require.Zero(t, repo.RateLimitCalls)
		}
		require.Zero(t, repo.TempUnschedCalls)
	}
}
