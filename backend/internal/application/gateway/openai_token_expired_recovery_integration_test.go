//go:build unit

package gateway

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"

	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"

	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type tokenExpiredRecoveryOAuthClient struct {
	refreshCalls int32
	response     *openai.TokenResponse
}

func (c *tokenExpiredRecoveryOAuthClient) ExchangeCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	return nil, nil
}

func (c *tokenExpiredRecoveryOAuthClient) RefreshToken(context.Context, string, string) (*openai.TokenResponse, error) {
	return c.RefreshTokenWithClientID(context.Background(), "", "", "")
}

func (c *tokenExpiredRecoveryOAuthClient) RefreshTokenWithClientID(context.Context, string, string, string) (*openai.TokenResponse, error) {
	atomic.AddInt32(&c.refreshCalls, 1)
	if c.response != nil {
		return c.response, nil
	}
	return &openai.TokenResponse{
		AccessToken:  "refreshed-access-token",
		RefreshToken: "refreshed-refresh-token",
		ExpiresIn:    3600,
	}, nil
}

func runOpenAIGatewayServiceAuthRecovery(t *testing.T, errorBody string) {
	t.Helper()

	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		{
			StatusCode: http.StatusUnauthorized,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(errorBody)),
		},
		{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"id":"resp-after-refresh","model":"gpt-5.5","status":"completed","usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`)),
		},
	}}
	account := &domain.Account{
		ID:          903,
		Name:        "codex-oauth-token-expired",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token":       "expired-access-token",
			"refresh_token":      "refresh-token",
			"expires_at":         time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
			"chatgpt_account_id": "chatgpt-account-903",
			"base_url":           "https://example.invalid",
		},
	}
	repo := &refreshAPIAccountRepo{account: account}
	cache := newOpenAITokenCacheStub()
	oauthClient := &tokenExpiredRecoveryOAuthClient{}
	oauthService := openaiupstream.NewOpenAIOAuthService(nil, oauthClient)
	defer oauthService.Stop()
	tokenProvider := openaiupstream.NewOpenAITokenProvider(repo, cache, oauthService)
	tokenProvider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), openaiupstream.NewOpenAITokenRefresher(oauthService, repo))

	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = false
	svc := &OpenAIGatewayService{
		cfg:                 cfg,
		httpUpstream:        upstream,
		openAITokenProvider: nilcontract.Normalize[GatewayOpenAITokenProvider](tokenProvider),
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request.Header.Set("Content-Type", "application/json")

	result, err := svc.Forward(context.Background(), c, account, []byte(`{"model":"gpt-5.5","stream":false,"input":"hello"}`))

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "resp-after-refresh", result.ResponseID)
	require.Len(t, upstream.Requests, 2)
	require.Equal(t, int32(1), atomic.LoadInt32(&oauthClient.refreshCalls))
	require.Equal(t, "refreshed-access-token", account.GetOpenAIAccessToken())
	require.Equal(t, "refreshed-access-token", cache.tokens[domain.OpenAITokenCacheKey(account)])
}

func TestOpenAIGatewayService_TokenExpiredRefreshesAndReplaysSameAccount(t *testing.T) {
	runOpenAIGatewayServiceAuthRecovery(t, `{
  "detail": {"code": "token_expired", "message": "Your authentication token has expired. Please try refreshing it."},
  "error": {"code": "token_expired", "message": "Your authentication token has expired.", "param": null, "type": "invalid_request_error"},
  "status": 401
}`)
}

func TestOpenAIGatewayService_TeamGenericUnauthorizedRefreshesAndReplaysSameAccount(t *testing.T) {
	runOpenAIGatewayServiceAuthRecovery(t, `{"detail":"Unauthorized","status":401}`)
}

func TestOpenAIGatewayService_RefreshPrincipalChangeDoesNotReplayCurrentTurn(t *testing.T) {

	for _, changed := range []string{"account", "user", "plan"} {
		for _, passthrough := range []bool{false, true} {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/passthrough=%t/stream=%t", changed, passthrough, stream), func(t *testing.T) {
					upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
						workspaceRoutingResponse(http.StatusUnauthorized, `{"detail":"Unauthorized"}`),
						openAICompatSSECompletedResponse("resp-unsafe-replay", "gpt-5.5"),
					}}
					account := &domain.Account{ID: 904, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
						Status: domain.StatusActive, Schedulable: true, Concurrency: 1,
						Credentials: map[string]any{
							"access_token":       workspaceRoutingToken("workspace-a", "user-a"),
							"refresh_token":      "fixture-refresh-token",
							"expires_at":         time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
							"chatgpt_account_id": "workspace-a", "chatgpt_user_id": "user-a", "plan_type": "team",
						},
						Extra: map[string]any{"openai_passthrough": passthrough},
					}
					newAccount, newUser := "workspace-a", "user-a"
					if changed == "account" {
						newAccount = "workspace-b"
					} else if changed == "user" {
						newUser = "user-b"
					}
					newToken := workspaceRoutingToken(newAccount, newUser)
					if changed == "plan" {
						newToken = desktopAuthContextToken(t, "plus", time.Time{})
					}
					repo := &refreshAPIAccountRepo{account: account}
					cache := newOpenAITokenCacheStub()
					oauthClient := &tokenExpiredRecoveryOAuthClient{response: &openai.TokenResponse{
						AccessToken: newToken, RefreshToken: "rotated-fixture-refresh", ExpiresIn: 3600,
					}}
					oauthService := openaiupstream.NewOpenAIOAuthService(nil, oauthClient)
					t.Cleanup(oauthService.Stop)
					provider := openaiupstream.NewOpenAITokenProvider(repo, cache, oauthService)
					provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), openaiupstream.NewOpenAITokenRefresher(oauthService, repo))
					svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, openAITokenProvider: nilcontract.Normalize[GatewayOpenAITokenProvider](provider)}
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
					body := []byte(fmt.Sprintf(`{"model":"gpt-5.5","stream":%t,"input":"hello"}`, stream))
					result, err := svc.Forward(context.Background(), c, account, body)
					require.Nil(t, result)
					var failover *domain.UpstreamFailoverError
					require.ErrorAs(t, err, &failover)
					require.Equal(t, domain.GatewayFailureReason("openai_oauth_account_changed"), failover.Reason)
					require.Len(t, upstream.Requests, 1, "the original turn must not be replayed under the new principal")
					require.Equal(t, int32(1), atomic.LoadInt32(&oauthClient.refreshCalls))
					require.Equal(t, newAccount, repo.account.GetChatGPTAccountID(), "persist the refreshed identity for subsequent requests")
					require.Equal(t, newUser, repo.account.GetChatGPTUserID())
				})
			}
		}
	}
}

func TestOpenAIGatewayService_WSRefreshPrincipalChangeDoesNotFallbackToHTTP(t *testing.T) {

	for _, stage := range []string{"handshake", "event", "handshake-plan", "event-plan"} {
		t.Run(stage, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Gateway.OpenAIWS.Enabled = true
			cfg.Gateway.OpenAIWS.OAuthEnabled = true
			cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
			cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
			cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
			account := &domain.Account{ID: 905, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
				Status: domain.StatusActive, Schedulable: true, Concurrency: 1,
				Credentials: map[string]any{
					"access_token": workspaceRoutingToken("workspace-a", "user-a"), "refresh_token": "fixture-refresh",
					"expires_at":         time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
					"chatgpt_account_id": "workspace-a", "chatgpt_user_id": "user-a", "plan_type": "team",
				}, Extra: map[string]any{"responses_websockets_v2_enabled": true},
			}
			repo := &refreshAPIAccountRepo{account: account}
			cache := newOpenAITokenCacheStub()
			refreshedToken := workspaceRoutingToken("workspace-a", "user-b")
			if strings.HasSuffix(stage, "-plan") {
				refreshedToken = desktopAuthContextToken(t, "plus", time.Time{})
			}
			oauthClient := &tokenExpiredRecoveryOAuthClient{response: &openai.TokenResponse{
				AccessToken: refreshedToken, RefreshToken: "rotated-fixture-refresh", ExpiresIn: 3600,
			}}
			oauthService := openaiupstream.NewOpenAIOAuthService(nil, oauthClient)
			t.Cleanup(oauthService.Stop)
			provider := openaiupstream.NewOpenAITokenProvider(repo, cache, oauthService)
			provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), openaiupstream.NewOpenAITokenRefresher(oauthService, repo))
			pool := openaiws.NewOpenAIWSConnPool(cfg)
			t.Cleanup(pool.Close)
			var dialCount func() int
			if strings.HasPrefix(stage, "handshake") {
				dialer := &openAIWSRejectDialer{statusCode: http.StatusUnauthorized, responseBody: []byte(`{"detail":"Unauthorized"}`)}
				pool.SetClientDialerForTest(dialer)
				dialCount = func() int { return int(dialer.dialCount.Load()) }
			} else {
				dialer := &openAIWSCaptureDialer{conn: &openAIWSCaptureConn{events: [][]byte{
					[]byte(`{"type":"error","error":{"code":"token_expired"}}`),
				}}}
				pool.SetClientDialerForTest(dialer)
				dialCount = dialer.DialCount
			}
			upstream := &testutil.HttpUpstreamRecorder{Resp: openAICompatSSECompletedResponse("resp-unsafe-http-fallback", "gpt-5.5")}
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, openAITokenProvider: nilcontract.Normalize[GatewayOpenAITokenProvider](provider),
				openaiWSResolver: openaiws.NewOpenAIWSProtocolResolver(cfg), openaiWSPool: pool, toolCorrector: NewCodexToolCorrector()}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			result, err := svc.Forward(context.Background(), c, account, []byte(`{"model":"gpt-5.5","stream":true,"input":"hello"}`))
			require.Nil(t, result)
			var failover *domain.UpstreamFailoverError
			require.ErrorAs(t, err, &failover)
			require.Equal(t, domain.GatewayFailureReason("openai_oauth_account_changed"), failover.Reason)
			require.Equal(t, int32(1), atomic.LoadInt32(&oauthClient.refreshCalls))
			require.Equal(t, 1, dialCount(), "a new principal must not reconnect the original turn")
			require.Empty(t, upstream.Requests, "a principal change must not trigger HTTP replay")
		})
	}
}
