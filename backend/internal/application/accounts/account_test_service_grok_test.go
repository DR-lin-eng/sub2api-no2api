//go:build unit

package accounts

import (
	context "context"
	io "io"
	http "net/http"
	httptest "net/http/httptest"
	strings "strings"
	testing "testing"
	time "time"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	nilcontract "github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	testutil "github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	gin "github.com/gin-gonic/gin"
	require "github.com/stretchr/testify/require"
	gjson "github.com/tidwall/gjson"
)

type grokAccountTestRateLimitRepo struct {
	*testutil.MockAccountRepoForGemini
	rateLimitedCalls int
	resetAt          time.Time
}

func (r *grokAccountTestRateLimitRepo) SetRateLimited(_ context.Context, _ int64, resetAt time.Time) error {
	r.rateLimitedCalls++
	r.resetAt = resetAt
	return nil
}

func TestAccountTestService_TestAccountConnection_GrokUsesXAIResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := &domain.Account{
		ID:          13,
		Name:        "grok-oauth",
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token":  "grok-access-token",
			"refresh_token": "grok-refresh-token",
			"expires_at":    time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
			"model_mapping": map[string]any{
				"grok": "grok-4.3",
			},
		},
	}
	repo := &testutil.MockAccountRepoForGemini{
		AccountsByID: map[int64]*domain.Account{account.ID: account},
	}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(
			"data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
				"data: {\"type\":\"response.completed\"}\n\n",
		)),
	}}
	svc := &AccountTestService{
		accountRepo:       repo,
		grokTokenProvider: nilcontract.Normalize[AccountGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, nil)),
		httpUpstream:      upstream,
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/13/test", nil)

	err := svc.TestAccountConnection(c, account.ID, "grok", "", gatewaycore.AccountTestModeDefault)
	require.NoError(t, err)

	require.Equal(t, "https://cli-chat-proxy.grok.com/v1/responses", upstream.LastReq.URL.String())
	require.Equal(t, "Bearer grok-access-token", upstream.LastReq.Header.Get("Authorization"))
	require.Equal(t, domain.GrokCLIVersion, upstream.LastReq.Header.Get("X-Grok-Client-Version"))
	require.Equal(t, "application/json, text/event-stream", upstream.LastReq.Header.Get("Accept"))
	require.Equal(t, "grok-4.3", gjson.GetBytes(upstream.LastBody, "model").String())
	require.Equal(t, domain.GrokQuotaProbeInput, gjson.GetBytes(upstream.LastBody, "input").String())
	require.True(t, gjson.GetBytes(upstream.LastBody, "stream").Bool())
	require.False(t, gjson.GetBytes(upstream.LastBody, "max_output_tokens").Exists())
	require.False(t, gjson.GetBytes(upstream.LastBody, "store").Exists())
	require.NotContains(t, rec.Body.String(), "claude")
	require.Contains(t, rec.Body.String(), `"model":"grok-4.3"`)
	require.Contains(t, rec.Body.String(), `"type":"test_complete"`)
}

func TestAccountTestService_TestAccountConnection_GrokDefaultsEmptyModelTo45(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := &domain.Account{
		ID:          16,
		Name:        "grok-oauth-default-model",
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token":  "grok-access-token",
			"refresh_token": "grok-refresh-token",
			"expires_at":    time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
		},
	}
	repo := &testutil.MockAccountRepoForGemini{AccountsByID: map[int64]*domain.Account{account.ID: account}}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(
			"data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
				"data: {\"type\":\"response.completed\"}\n\n",
		)),
	}}
	svc := &AccountTestService{
		accountRepo:       repo,
		grokTokenProvider: nilcontract.Normalize[AccountGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, nil)),
		httpUpstream:      upstream,
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/16/test", nil)

	err := svc.TestAccountConnection(c, account.ID, "", "", gatewaycore.AccountTestModeDefault)

	require.NoError(t, err)
	require.Equal(t, domain.GrokDefaultResponsesModel, gjson.GetBytes(upstream.LastBody, "model").String())
	require.Contains(t, recorder.Body.String(), `"model":"grok-4.5"`)
}

func TestAccountTestService_Grok429PersistsRateLimitReset(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := &domain.Account{
		ID:          14,
		Name:        "grok-oauth-limited",
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token":  "grok-access-token",
			"refresh_token": "grok-refresh-token",
			"expires_at":    time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
		},
	}
	baseRepo := &testutil.MockAccountRepoForGemini{AccountsByID: map[int64]*domain.Account{account.ID: account}}
	repo := &grokAccountTestRateLimitRepo{MockAccountRepoForGemini: baseRepo}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusTooManyRequests,
		Header:     http.Header{"Retry-After": []string{"45"}},
		Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"rate limited"}}`)),
	}}
	svc := &AccountTestService{
		accountRepo:       repo,
		grokTokenProvider: nilcontract.Normalize[AccountGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, nil)),
		httpUpstream:      upstream,
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/14/test", nil)

	err := svc.TestAccountConnection(c, account.ID, "grok", "", gatewaycore.AccountTestModeDefault)

	require.Error(t, err)
	require.Equal(t, 1, repo.rateLimitedCalls)
	require.WithinDuration(t, time.Now().Add(45*time.Second), repo.resetAt, time.Second)
}

func TestAccountTestService_Grok429WithoutQuotaHeadersUsesFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	account := &domain.Account{
		ID: 15, Name: "grok-oauth-limited-no-headers", Platform: domain.PlatformGrok,
		Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Concurrency: 1,
		Credentials: map[string]any{
			"access_token":  "grok-access-token",
			"refresh_token": "grok-refresh-token",
			"expires_at":    time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
		},
	}
	baseRepo := &testutil.MockAccountRepoForGemini{AccountsByID: map[int64]*domain.Account{account.ID: account}}
	repo := &grokAccountTestRateLimitRepo{MockAccountRepoForGemini: baseRepo}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusTooManyRequests,
		Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"quota exhausted"}}`)),
	}}
	svc := &AccountTestService{
		accountRepo: repo, grokTokenProvider: nilcontract.Normalize[AccountGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, nil)), httpUpstream: upstream,
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/15/test", nil)
	before := time.Now()

	err := svc.TestAccountConnection(c, account.ID, "grok", "", gatewaycore.AccountTestModeDefault)

	require.Error(t, err)
	require.Equal(t, 1, repo.rateLimitedCalls)
	require.WithinDuration(t, before.Add(domain.GrokRateLimitFallbackCooldown), repo.resetAt, time.Second)
}

func TestAccountTestServiceGrokAPIKeyUsesXAIResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := &domain.Account{
		ID:          54,
		Name:        "grok-api-key",
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeAPIKey,
		Concurrency: 2,
		Credentials: map[string]any{
			"api_key":  "xai-test-key",
			"base_url": "https://api.x.ai/v1",
		},
	}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(
			"data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
				"data: {\"type\":\"response.completed\"}\n\n",
		)),
	}}
	svc := &AccountTestService{httpUpstream: upstream}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/54/test", nil)

	err := svc.testGrokAccountConnection(c, account, "grok")
	require.NoError(t, err)
	require.Equal(t, "https://api.x.ai/v1/responses", upstream.LastReq.URL.String())
	require.Equal(t, "Bearer xai-test-key", upstream.LastReq.Header.Get("Authorization"))
	require.Contains(t, recorder.Body.String(), `"type":"test_complete"`)
}

func TestAccountTestServiceGrokAPIKeyAllowsConfiguredHTTPWhenGlobalPolicyDoes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := &domain.Account{
		ID:          55,
		Name:        "grok-api-key-http",
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeAPIKey,
		Concurrency: 1,
		Credentials: map[string]any{
			"api_key":  "third-party-key",
			"base_url": "http://grok.example.test/v1",
		},
	}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(
			"data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
				"data: {\"type\":\"response.completed\"}\n\n",
		)),
	}}
	svc := &AccountTestService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/55/test", nil)

	err := svc.testGrokAccountConnection(c, account, "grok")
	require.NoError(t, err)
	require.Equal(t, "http://grok.example.test/v1/responses", upstream.LastReq.URL.String())
	require.Equal(t, "Bearer third-party-key", upstream.LastReq.Header.Get("Authorization"))
	require.Empty(t, upstream.LastReq.Header.Get("X-Grok-Client-Version"))
	require.Contains(t, recorder.Body.String(), `"type":"test_complete"`)
}

func TestAccountTestServiceGrokOAuthPaymentRequiredTemporarilyUnschedulesAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := healthyGrokOAuthGatewayTestAccount(56, "access-token")
	repo := &testutil.GrokQuotaAccountRepo{}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusPaymentRequired,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"code":"personal-team-blocked:spending-limit"}`)),
	}}
	svc := &AccountTestService{
		accountRepo:       repo,
		grokTokenProvider: nilcontract.Normalize[AccountGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, nil)),
		httpUpstream:      upstream,
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/56/test", nil)
	before := time.Now()

	err := svc.testGrokAccountConnection(c, account, "grok")

	require.Error(t, err)
	require.Equal(t, 1, repo.TempUnschedCalls)
	require.Equal(t, account.ID, repo.LastTempUnschedID)
	require.Equal(t, "grok payment required", repo.LastTempUnschedReason)
	require.WithinDuration(t, before.Add(30*time.Minute), repo.LastTempUnschedUntil, time.Second)
	require.Contains(t, recorder.Body.String(), `"type":"error"`)
	require.Contains(t, recorder.Body.String(), "Grok Responses API returned 402")
}
