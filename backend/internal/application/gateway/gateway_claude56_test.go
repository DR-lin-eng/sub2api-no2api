package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestClaude56NativeAndResponses(t *testing.T) {
	for _, model := range []string{claude.Opus56, claude.Sonnet56} {
		t.Run(model, func(t *testing.T) {
			body := []byte(`{"model":"` + model + `","thinking":{"type":"adaptive"},"output_config":{"effort":"medium"},"messages":[{"role":"user","content":"hi"}]}`)
			out, _ := normalizeClaudeOAuthRequestBody(body, model, claudeOAuthNormalizeOptions{})
			require.False(t, gjson.GetBytes(out, "temperature").Exists())
			require.NoError(t, validateClaude55Request(out, model))
			require.NoError(t, validateClaude55Request([]byte(`{"temperature":null,"top_p":null,"top_k":null,"thinking":{"type":"adaptive","budget_tokens":null},"tool_choice":{"type":"auto"}}`), model))
			for _, bad := range []string{`"temperature":0`, `"temperature":"1"`, `"top_p":1`, `"temperature":1,"top_p":0.99`, `"top_k":0`, `"thinking":{"type":"adaptive","budget_tokens":1}`, `"thinking":{"type":"disabled"}`, `"thinking":{"type":"between_tools"}`, `"tool_choice":{"type":"any"}`, `"output_config":{"effort":"none"}`} {
				require.ErrorContains(t, validateClaude55Request([]byte("{"+bad+"}"), model), model, bad)
			}
			for _, effort := range []string{"", "low", "medium", "high", "xhigh", "max", "none"} {
				req := &apicompat.ResponsesRequest{Model: model, Input: json.RawMessage(`"hi"`), Reasoning: &apicompat.ResponsesReasoning{Effort: effort}}
				converted, err := apicompat.ResponsesToAnthropicRequest(req)
				if effort == "none" {
					require.Error(t, err)
					continue
				}
				require.NoError(t, err)
				require.Equal(t, "adaptive", converted.Thinking.Type)
				want := effort
				if want == "" {
					want = "medium"
				}
				require.Equal(t, want, converted.OutputConfig.Effort)
				val := 1.0
				req.Temperature = &val
				_, err = apicompat.ResponsesToAnthropicRequest(req)
				require.NoError(t, err)
				val = 0.5
				_, err = apicompat.ResponsesToAnthropicRequest(req)
				require.ErrorContains(t, err, "temperature")
				req.Temperature, req.TopP = nil, &val
				_, err = apicompat.ResponsesToAnthropicRequest(req)
				require.ErrorContains(t, err, "top_p")
				val = 0.99
				_, err = apicompat.ResponsesToAnthropicRequest(req)
				require.NoError(t, err)
			}
		})
	}
}

func TestClaude56CodexMetadata(t *testing.T) {
	for model, name := range map[string]string{claude.Opus56: "Claude Opus 5.6", claude.Sonnet56: "Claude Sonnet 5.6"} {
		for _, id := range []string{model, "global.anthropic." + model, model + "@20261221"} {
			raw, err := buildLocalCodexModelsManifestBody([]string{id}, nil)
			require.NoError(t, err)
			entry := gjson.GetBytes(raw, "models.0")
			require.Equal(t, name, entry.Get("display_name").String(), string(raw))
			require.Equal(t, int64(1000000), entry.Get("context_window").Int())
			require.Equal(t, int64(128000), entry.Get("max_output_tokens").Int())
			require.Equal(t, "medium", entry.Get("default_reasoning_level").String())
			require.JSONEq(t, `["low","medium","high","xhigh","max"]`, entry.Get("supported_reasoning_levels.#.effort").Raw)
		}
	}
}

type claude56Channel struct{ GatewayChannelReader }

func (claude56Channel) GetChannelForGroup(context.Context, int64) (*domain.Channel, error) {
	return &domain.Channel{FeaturesConfig: map[string]any{domain.FeatureKeyBedrockCCCompat: true}}, nil
}

func TestClaude56BedrockProfileAndCompat(t *testing.T) {
	svc := &GatewayService{channelService: claude56Channel{}}
	groupID := int64(1)
	for _, model := range []string{claude.Opus56, claude.Sonnet56, "claude-sonnet-5-5"} {
		profile := "global.anthropic." + model
		for _, region := range []string{"us-east-1", "eu-west-1", "ap-southeast-2"} {
			account := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeBedrock, Credentials: map[string]any{"aws_region": region}}
			for _, id := range []string{model, profile} {
				got, ok := ResolveBedrockModelID(account, id)
				require.True(t, ok)
				require.Equal(t, profile, got)
			}
		}
		raw := []byte(`{"model":"alias","max_tokens":123,"messages":[{"role":"user","content":"hello"}],"output_config":{"effort":"xhigh","extra":1,"format":{"schema":{"type":"object"}}}}`)
		prepared, err := PrepareBedrockRequestBodyWithTokens(raw, profile, nil, false)
		require.NoError(t, err)
		require.JSONEq(t, `{"effort":"xhigh"}`, gjson.GetBytes(prepared, "output_config").Raw)
		require.JSONEq(t, `{"type":"object"}`, gjson.GetBytes(prepared, "messages.0.content.1.text").String())
		require.False(t, gjson.GetBytes(prepared, "model").Exists())
		prepared, err = PrepareBedrockRequestBodyWithTokens([]byte(`{"messages":[],"output_config":{"effort":null}}`), profile, nil, false)
		require.NoError(t, err)
		require.False(t, gjson.GetBytes(prepared, "output_config").Exists())
		if model == "claude-sonnet-5-5" {
			continue
		}
		account := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeBedrock, Credentials: map[string]any{"aws_region": "us-east-1", "model_mapping": map[string]any{"alias": profile, "regional": "us.anthropic." + model}}}
		mapped, ok := ResolveBedrockModelID(account, "regional")
		require.True(t, ok)
		require.Equal(t, "us.anthropic."+model, mapped)
		for _, thinking := range []string{`{"type":"enabled"}`, `{"type":"enabled","budget_tokens":123}`, `{"type":"adaptive","budget_tokens":123}`, `{"type":"disabled"}`} {
			body := []byte(`{"model":"alias","messages":[],"thinking":` + thinking + `,"output_config":{"effort":"high"}}`)
			c := newVertexBetaTestContext(t, "")
			require.Equal(t, body, svc.ApplyBedrockCCCompat(c, body, "alias", account, nil))
			converted := svc.ApplyBedrockCCCompat(c, body, "alias", account, &groupID)
			if strings.Contains(thinking, "disabled") {
				require.Equal(t, "disabled", gjson.GetBytes(converted, "thinking.type").String())
				require.ErrorContains(t, validateClaude55Request(converted, profile), "requires adaptive")
				continue
			}
			require.NoError(t, validateClaude55Request(converted, profile))
			require.JSONEq(t, `{"type":"adaptive"}`, gjson.GetBytes(converted, "thinking").Raw)
		}
	}
}

func TestClaude56ToolsetBetaAcrossBuilders(t *testing.T) {
	ctx := context.Background()
	svc := &GatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{InjectBetaForAPIKey: true}}}
	const legacy = claude.BetaFineGrainedToolStreaming
	const keep = "context-1m-2025-08-07"
	for _, model := range []string{claude.Opus56, claude.Sonnet56} {
		body := []byte(`{"model":"` + model + `","tools":[{"type":"browser_toolset_20260801","eager_input_streaming":true}],"messages":[{"role":"user","content":"hi"}]}`)
		tokens := []string{legacy, keep}
		prepared, err := PrepareBedrockRequestBodyWithTokens(body, "global.anthropic."+model, tokens, false)
		require.NoError(t, err)
		require.NotContains(t, gjson.GetBytes(prepared, "anthropic_beta").Raw, legacy)
		require.Contains(t, gjson.GetBytes(prepared, "anthropic_beta").Raw, keep)
		require.Equal(t, []string{legacy, keep}, tokens)
		for _, source := range []string{"client", "injected", "override"} {
			account := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "key"}}
			header := ""
			if source == "client" {
				header = legacy + "," + keep
			}
			if source == "override" {
				account.Credentials[domain.CredKeyHeaderOverrideEnabled] = true
				account.Credentials[domain.CredKeyHeaderOverrides] = map[string]any{"anthropic-beta": legacy + "," + keep}
			}
			c := newVertexBetaTestContext(t, header)
			check := func(req *http.Request, err error) {
				t.Helper()
				require.NoError(t, err)
				got := GetHeaderRaw(req.Header, "anthropic-beta")
				require.NotContains(t, got, legacy)
				if source != "injected" {
					require.Contains(t, got, keep)
				} else {
					require.NotEmpty(t, got)
				}
			}
			normal, sent, err := svc.BuildUpstreamRequest(ctx, c, account, body, "key", "apikey", model, false, false)
			check(normal, err)
			require.True(t, gjson.GetBytes(sent, "tools.0.eager_input_streaming").Bool())
			count, _, err := svc.buildCountTokensRequest(ctx, c, account, body, "key", "apikey", model, false)
			check(count, err)
			if source == "injected" {
				continue
			}
			pass, _, err := svc.BuildUpstreamRequestAnthropicAPIKeyPassthrough(ctx, c, account, body, "key")
			check(pass, err)
			check(svc.buildCountTokensRequestAnthropicAPIKeyPassthrough(ctx, c, account, body, "key"))
			native, _, err := (&OpenAIGatewayService{}).buildNativeAnthropicUpstreamRequest(ctx, c, account, body, "key", "https://api.anthropic.com/v1/messages")
			check(native, err)
			if source == "client" {
				vertex, _, err := svc.BuildUpstreamRequest(ctx, c, newVertexServiceAccount(10), body, "token", "service_account", model+"@20261221", false, false)
				check(vertex, err)
			}
		}
	}
	for _, model := range []string{claude.Opus56, "claude-sonnet-5-5", "claude-haiku-5-5@20261007", "claude-opus-5-5", "claude-sonnet-5-60"} {
		for _, tool := range []string{"computer_20251124", "computer_toolset_20260801"} {
			h := http.Header{"Anthropic-Beta": []string{keep, legacy}}
			filterClaudeToolsetBeta(h, []byte(`{"tools":[{"type":"`+tool+`"}]}`), model)
			drop := tool == "computer_toolset_20260801" && model != "claude-opus-5-5" && model != "claude-sonnet-5-60"
			require.Equal(t, !drop, strings.Contains(strings.Join(h.Values("Anthropic-Beta"), ","), legacy))
			require.Equal(t, keep, h.Get("Anthropic-Beta"))
		}
	}
}

func TestClaude56FastOnlyOnNativeOpus(t *testing.T) {
	native := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey}
	tier := AnthropicSpeedServiceTier(native, "fast", claude.Opus56)
	require.NotNil(t, tier)
	require.Nil(t, AnthropicSpeedServiceTier(native, "fast", claude.Sonnet56))
	require.Nil(t, AnthropicSpeedServiceTier(&domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeBedrock}, "fast", claude.Opus56))
	result := &domain.ForwardResult{ServiceTier: tier, UpstreamResponseServiceTier: "standard"}
	ApplyForwardServiceTierBillingResolution(native, result)
	require.Nil(t, result.ServiceTier)
}

func TestClaude56NativeMessagesValidateAfterMapping(t *testing.T) {
	for _, model := range []string{claude.Opus56, claude.Sonnet56} {
		account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"alias": model}}}
		c := newVertexBetaTestContext(t, "")
		_, err := (&OpenAIGatewayService{}).forwardAnthropicViaNativeAnthropicEndpoint(context.Background(), c, account, []byte(`{"model":"alias","temperature":0.5,"messages":[]}`), "")
		require.ErrorContains(t, err, model)
		require.Equal(t, 400, c.Writer.Status())
	}
}

func BenchmarkClaude56ValidationLargeHistory(b *testing.B) {
	body := []byte(`{"model":"claude-opus-5-6","messages":[{"role":"user","content":"` + strings.Repeat("x", 1<<20) + `"}],"thinking":{"type":"adaptive"},"output_config":{"effort":"high"}}`)
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := validateClaude55Request(body, claude.Opus56); err != nil {
			b.Fatal(err)
		}
	}
}
