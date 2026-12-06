//go:build unit

package gateway

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIFailoverSideEffects_401FollowsTempUnschedScope(t *testing.T) {
	cases := []struct {
		name         string
		scopes       []string
		body         []byte
		poolMode     bool
		oauth        bool
		wantModel    bool
		wantTemp     bool
		wantSetError bool
		wantBlocked  bool
	}{
		{name: "显式模型级 只冷却模型", scopes: []string{domain.TempUnschedScopeModel}, wantModel: true},
		{name: "显式模型级 池模式 只冷却模型", scopes: []string{domain.TempUnschedScopeModel}, poolMode: true, wantModel: true},
		{name: "缺省 走认证错误处理", scopes: []string{""}, wantSetError: true, wantBlocked: true},
		{name: "显式账号级 走认证错误处理", scopes: []string{domain.TempUnschedScopeAccount}, wantSetError: true, wantBlocked: true},
		{name: "首条命中为账号级 走认证错误处理", scopes: []string{domain.TempUnschedScopeAccount, domain.TempUnschedScopeModel}, wantSetError: true, wantBlocked: true},
		{name: "缺省 池模式 保持跳过", scopes: []string{""}, poolMode: true},
		{name: "显式模型级 token_revoked 走认证错误处理", scopes: []string{domain.TempUnschedScopeModel}, body: testutil.TempUnschedScopeRevoked401Body, wantSetError: true, wantBlocked: true},
		{name: "显式模型级 detail Unauthorized 走认证错误处理", scopes: []string{domain.TempUnschedScopeModel}, body: testutil.TempUnschedScopeDetail401Body, wantSetError: true, wantBlocked: true},
		{name: "显式模型级 token_revoked 池模式 保持跳过", scopes: []string{domain.TempUnschedScopeModel}, body: testutil.TempUnschedScopeRevoked401Body, poolMode: true},
		{name: "显式模型级 OAuth 走刷新窗口", scopes: []string{domain.TempUnschedScopeModel}, oauth: true, wantTemp: true, wantBlocked: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &testutil.TempUnschedScopeRepoStub{}
			gateway := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil))}
			account := testutil.NewTempUnschedScope401Account(domain.PlatformOpenAI, tc.scopes...)
			if tc.poolMode {
				account.Credentials["pool_mode"] = true
			}
			if tc.oauth {
				account.Type = domain.AccountTypeOAuth
				account.Credentials["refresh_token"] = "rt"
			}
			body := tc.body
			if body == nil {
				body = testutil.TempUnschedScope401Body
			}

			require.True(t, gateway.shouldFailoverOpenAIUpstreamResponse(http.StatusUnauthorized, "unauthorized", body))
			gateway.handleFailoverSideEffects(context.Background(), &http.Response{
				StatusCode: http.StatusUnauthorized,
				Header:     http.Header{},
			}, account, body, "gpt-5.4")

			require.Equal(t, tc.wantTemp, repo.TempCalls == 1, "SetTempUnschedulable=%d", repo.TempCalls)
			require.Equal(t, tc.wantSetError, repo.ErrorCalls == 1, "SetError=%d", repo.ErrorCalls)
			require.Equal(t, tc.wantBlocked, gateway.IsOpenAIAccountRuntimeBlocked(account))
			if tc.wantModel {
				require.Len(t, repo.ModelRateLimitCalls, 1)
				require.Equal(t, "gpt-5.4", repo.ModelRateLimitCalls[0].Scope)
			} else {
				require.Empty(t, repo.ModelRateLimitCalls)
			}
		})
	}
}

// 计数入口把实际发往上游的模型交给错误处理：显式模型级 401 规则只冷却该模型，不把整号置为 error。
func TestCountTokensEntries_ExplicitModelScope401OnlyCoolsModel(t *testing.T) {

	unauthorized := func() *http.Response {
		return &http.Response{
			StatusCode: http.StatusUnauthorized,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"unauthorized"}}`)),
		}
	}
	cfg := &config.Config{
		Gateway:  config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize},
		Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{Enabled: false, AllowInsecureHTTP: true}},
	}
	newContext := func(path string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		return c, rec
	}

	t.Run("openai count_tokens as anthropic", func(t *testing.T) {
		repo := &testutil.TempUnschedScopeRepoStub{}
		upstream := &testutil.HttpUpstreamRecorder{Resp: unauthorized()}
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, cfg, nil, nil))}
		account := testutil.NewTempUnschedScope401Account(domain.PlatformOpenAI, domain.TempUnschedScopeModel)
		account.Credentials["api_key"] = "sk-test"
		account.Credentials["base_url"] = "http://upstream.example"
		account.Concurrency = 1
		body := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hello"}]}`)
		c, _ := newContext("/v1/messages/count_tokens", body)

		require.Error(t, svc.ForwardCountTokensAsAnthropic(context.Background(), c, account, body, "gpt-5.4"))

		require.Equal(t, "gpt-5.4", gjson.GetBytes(upstream.LastBody, "model").String())
		require.Zero(t, repo.ErrorCalls)
		require.Zero(t, repo.TempCalls)
		require.Len(t, repo.ModelRateLimitCalls, 1)
		require.Equal(t, "gpt-5.4", repo.ModelRateLimitCalls[0].Scope)
	})

	t.Run("openai responses input_tokens", func(t *testing.T) {
		repo := &testutil.TempUnschedScopeRepoStub{}
		upstream := &testutil.HttpUpstreamRecorder{Resp: unauthorized()}
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, cfg, nil, nil))}
		account := testutil.NewTempUnschedScope401Account(domain.PlatformOpenAI, domain.TempUnschedScopeModel)
		account.Credentials["api_key"] = "sk-test"
		account.Credentials["model_mapping"] = map[string]any{"gpt-5.4": "gpt-5.4-upstream"}
		account.Concurrency = 1
		body := []byte(`{"model":"gpt-5.4","input":"hello"}`)
		c, _ := newContext("/v1/responses/input_tokens", body)

		require.Error(t, svc.ForwardResponsesInputTokens(context.Background(), c, account, body))

		require.NotNil(t, upstream.LastReq)
		require.Equal(t, "gpt-5.4-upstream", gjson.GetBytes(upstream.LastBody, "model").String())
		require.Zero(t, repo.ErrorCalls)
		require.Zero(t, repo.TempCalls)
		require.Len(t, repo.ModelRateLimitCalls, 1)
		require.Equal(t, "gpt-5.4-upstream", repo.ModelRateLimitCalls[0].Scope)
	})

	for _, passthrough := range []bool{false, true} {
		name := "anthropic count_tokens"
		if passthrough {
			name = "anthropic count_tokens api key passthrough"
		}
		t.Run(name, func(t *testing.T) {
			repo := &testutil.TempUnschedScopeRepoStub{}
			upstream := &anthropicHTTPUpstreamRecorder{resp: unauthorized()}
			svc := &GatewayService{
				cfg:                  cfg,
				responseHeaderFilter: gatewayprotocol.CompileResponseHeaderFilter(cfg),
				httpUpstream:         upstream,
				rateLimitService:     nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, cfg, nil, nil)),
			}
			account := testutil.NewTempUnschedScope401Account(domain.PlatformAnthropic, domain.TempUnschedScopeModel)
			account.Credentials["api_key"] = "upstream-anthropic-key"
			account.Credentials["base_url"] = "https://api.anthropic.com"
			account.Credentials["model_mapping"] = map[string]any{"claude-sonnet-4-5": "claude-sonnet-4-5-upstream"}
			account.Concurrency = 1
			if passthrough {
				account.Extra = map[string]any{"anthropic_passthrough": true}
			}
			body := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hello"}]}`)
			c, _ := newContext("/v1/messages/count_tokens", body)
			parsed := &gatewayprotocol.ParsedRequest{Body: gatewayprotocol.NewRequestBodyRef(body), Model: "claude-sonnet-4-5"}

			require.Error(t, svc.ForwardCountTokens(context.Background(), c, account, parsed))

			require.NotNil(t, upstream.lastReq)
			require.Equal(t, "claude-sonnet-4-5-upstream", gjson.GetBytes(upstream.lastBody, "model").String())
			require.Zero(t, repo.ErrorCalls)
			require.Zero(t, repo.TempCalls)
			require.Len(t, repo.ModelRateLimitCalls, 1)
			require.Equal(t, "claude-sonnet-4-5-upstream", repo.ModelRateLimitCalls[0].Scope)
		})
	}
}

// Bedrock 故障转移入口与重试耗尽入口把实际发往上游的模型交给错误处理：显式模型级规则只冷却该模型。
func TestAnthropicFailoverEntries_ExplicitModelScopeOnlyCoolsModel(t *testing.T) {

	cfg := &config.Config{Gateway: config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}}
	newResponse := func(status int, body string) *http.Response {
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
	}

	t.Run("bedrock failover 401", func(t *testing.T) {
		repo := &testutil.TempUnschedScopeRepoStub{}
		upstream := &anthropicHTTPUpstreamRecorder{resp: newResponse(http.StatusUnauthorized, `{"message":"unauthorized"}`)}
		svc := &GatewayService{cfg: cfg, httpUpstream: upstream, rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, cfg, nil, nil))}
		account := testutil.NewTempUnschedScope401Account(domain.PlatformAnthropic, domain.TempUnschedScopeModel)
		account.Type = domain.AccountTypeBedrock
		account.Status = domain.StatusActive
		account.Schedulable = true
		account.Credentials["auth_mode"] = "apikey"
		account.Credentials["api_key"] = "bedrock-key"
		body := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hello"}]}`)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
		parsed := &gatewayprotocol.ParsedRequest{Body: gatewayprotocol.NewRequestBodyRef(body), Model: "claude-sonnet-4-5"}

		_, err := svc.ForwardBedrock(context.Background(), c, account, parsed, time.Now())

		var failover *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failover)
		require.NotNil(t, upstream.lastReq)
		require.Contains(t, upstream.lastReq.URL.Path, "anthropic.claude-sonnet-4-5-", "上游收到 Bedrock 模型 ID")
		require.Zero(t, repo.ErrorCalls)
		require.Zero(t, repo.TempCalls)
		require.Len(t, repo.ModelRateLimitCalls, 1)
		// 冷却键必须是调度器查找的键（账号映射后的模型名），而不是 Bedrock 模型 ID。
		scope := repo.ModelRateLimitCalls[0].Scope
		require.Equal(t, "claude-sonnet-4-5", scope)
		require.True(t, account.IsSchedulableForModelWithContext(context.Background(), "claude-sonnet-4-5"))
		account.Extra = map[string]any{domain.ModelRateLimitsKey: map[string]any{scope: map[string]any{"rate_limit_reset_at": time.Now().Add(10 * time.Minute).Format(time.RFC3339), "reason": "temp_unschedulable"}}}
		require.False(t, account.IsSchedulableForModelWithContext(context.Background(), "claude-sonnet-4-5"), "调度器按同一个键排除该模型")
	})

	t.Run("oauth retry exhausted 403", func(t *testing.T) {
		repo := &testutil.TempUnschedScopeRepoStub{}
		svc := &GatewayService{cfg: cfg, rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, cfg, nil, nil))}
		account := testutil.NewTempUnschedScopeAccount(domain.TempUnschedScopeModel, map[string]any{
			"error_code": float64(http.StatusForbidden),
			"keywords":   []any{"forbidden"},
		})
		account.Platform = domain.PlatformAnthropic
		account.Type = domain.AccountTypeOAuth

		svc.handleRetryExhaustedSideEffects(context.Background(), newResponse(http.StatusForbidden, `{"error":{"message":"forbidden"}}`), account, "claude-sonnet-4-5")

		require.Zero(t, repo.ErrorCalls)
		require.Zero(t, repo.TempCalls)
		require.Len(t, repo.ModelRateLimitCalls, 1)
		require.Equal(t, "claude-sonnet-4-5", repo.ModelRateLimitCalls[0].Scope)
	})
}
