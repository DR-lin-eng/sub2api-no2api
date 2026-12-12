//go:build unit

package gateway

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestResolveOpenAIServiceTierBillingCustomRelayOptIn(t *testing.T) {
	const flag = domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey
	cases := []struct {
		name    string
		account *domain.Account
		want    string
	}{
		{name: "OAuth uses the optional subscription rules", account: &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: map[string]any{}}, want: "priority"},
		{name: "setup token uses the optional subscription rules", account: &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeSetupToken, Extra: map[string]any{}}, want: "priority"},
		{name: "official API key honors actual downgrade", account: &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://api.openai.com/v1"}, Extra: map[string]any{flag: true}}, want: "default"},
		{name: "custom API key opt-in ignores default only", account: &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example/v1"}, Extra: map[string]any{flag: true}}, want: "priority"},
		{name: "custom API key is opt-in", account: &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example/v1"}, Extra: map[string]any{}}, want: "default"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveOpenAIServiceTierBilling(tc.account, "priority", "default")
			require.Equal(t, tc.want, got.Billing)
			require.Equal(t, "default", got.Observed)
		})
	}

	customRelay := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://relay.example/v1"}, Extra: map[string]any{flag: true}}
	require.Equal(t, "flex", ResolveOpenAIServiceTierBilling(customRelay, "priority", "flex").Billing)
	require.Empty(t, ResolveOpenAIServiceTierBilling(customRelay, "", "default").Billing)
}

func TestOpenAIServiceTierEndpointValidation(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"https://relay.example/v1", true},
		{"HTTP://relay.example/v1", true},
		{"https://api.openai.com/v1", false},
		{"https://API.OPENAI.COM./v1", false},
		{"https://api.openai.com.evil.example/v1", true},
		{"file:///tmp/api", false},
		{"", false},
	} {
		require.Equal(t, tc.want, domain.IsCustomOpenAIServiceTierEndpoint(tc.url), tc.url)
	}
}

func TestGPT63CodexSubscriptionBillingIsOptIn(t *testing.T) {
	service := &OpenAIGatewayService{cfg: &config.Config{}}
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	result := &domain.OpenAIForwardResult{UpstreamModel: "gpt-6.3-astra", Model: "gpt-6.3-astra-healthcare"}
	require.False(t, service.subscriptionLongContextExempt(account, result))
	requested, observed := "priority", "default"
	result.ServiceTier = &requested
	result.Usage.ServiceTier = &observed
	require.Equal(t, "default", *service.openAISettlementTier(account, result))
	service.cfg.Gateway.OpenAICodexSubscriptionBilling = true
	require.Equal(t, "priority", *service.openAISettlementTier(account, result))
	require.Equal(t, "default", *result.Usage.ServiceTier)
	require.True(t, service.subscriptionLongContextExempt(account, result))
	require.False(t, service.subscriptionLongContextExempt(&domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}, result))
	require.True(t, service.subscriptionLongContextExempt(account, &domain.OpenAIForwardResult{UpstreamModel: "gpt-6.1-sol"}))
}

func TestOpenAITierSettlementPriceAndAudit(t *testing.T) {
	for _, tc := range []struct {
		requested, observed, billed string
		enabled                     bool
	}{
		{"priority", "default", "default", false}, {"priority", "default", "priority", true},
		{"priority", "flex", "flex", true}, {"default", "priority", "default", true},
		{"default", "priority", "priority", false}, {"ultrafast", "default", "ultrafast", true},
	} {
		logs := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		svc := newOpenAIRecordUsageServiceForTest(logs, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
		acct := rawChatCompletionsTestAccount()
		acct.Extra = map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: tc.enabled}
		result := &domain.OpenAIForwardResult{RequestID: "fixture", Model: "gpt-6.3-astra", ServiceTier: &tc.requested,
			Usage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 10, ServiceTier: &tc.observed}}
		err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Account: acct, User: &domain.User{ID: 2}, APIKey: &domain.APIKey{ID: 1}, Result: result})
		require.NoError(t, err)
		require.Equal(t, tc.billed, *logs.LastLog.ServiceTier)
		expected, err := svc.billingService.CalculateCostWithServiceTier(result.Model, domain.UsageTokens{InputTokens: 1000, OutputTokens: 10}, 1, tc.billed)
		require.NoError(t, err)
		require.InDelta(t, expected.TotalCost, logs.LastLog.TotalCost, 1e-12)
		require.Equal(t, tc.observed, *result.Usage.ServiceTier)
	}
}

func TestOpenAITierBillingUsesPostPolicyTier(t *testing.T) {
	for _, viaResponses := range []bool{false, true} {
		response := `{"id":"chatcmpl_1","object":"chat.completion","model":"gpt-5.5","service_tier":"default","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":1}}`
		contentType := "application/json"
		if viaResponses {
			response = `data: {"type":"response.completed","response":{"id":"resp_1","object":"response","model":"gpt-5.5","service_tier":"default","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":10,"output_tokens":1}}}` + "\n\ndata: [DONE]\n\n"
			contentType = "text/event-stream"
		}
		captured := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{contentType}}, Body: io.NopCloser(strings.NewReader(response))}}
		svc := newOpenAIGatewayServiceWithSettings(t, openAIFastFilterPriorityPolicy())
		svc.cfg, svc.httpUpstream = rawChatCompletionsTestConfig(), captured
		acct := rawChatCompletionsTestAccount()
		acct.Extra = map[string]any{"openai_responses_supported": viaResponses, domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: true}
		body := []byte(`{"model":"gpt-5.5","messages":[{"role":"user","content":"hello"}],"service_tier":"priority"}`)
		result, err := svc.ForwardAsChatCompletions(context.Background(), astraTestContext("/v1/chat/completions", body), acct, body, "", "")
		require.NoError(t, err)
		require.NotContains(t, string(captured.LastBody), "service_tier")
		require.Nil(t, result.ServiceTier)
		require.Nil(t, svc.openAISettlementTier(acct, result))
		require.Equal(t, "default", *result.Usage.ServiceTier)
	}
}
