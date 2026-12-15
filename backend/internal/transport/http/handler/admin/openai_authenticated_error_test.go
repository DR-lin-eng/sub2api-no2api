//go:build unit

package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type deniedAdminOAuthClient struct {
	ports.OpenAIOAuthClient
	err error
}

func (p deniedAdminOAuthClient) RefreshTokenWithClientID(context.Context, string, string, string) (*openai.TokenResponse, error) {
	return nil, p.err
}

type deniedExchangeClient struct {
	ports.OpenAIOAuthClient
	ports.OpenAISIWCOAuthClient
	flow, challenge string
	calls           int
}

func (p *deniedExchangeClient) ExchangeCode(_ context.Context, _, verifier, _, _, _ string) (*openai.TokenResponse, error) {
	p.flow = "codex"
	return p.reject(verifier, "OPENAI_OAUTH_TOKEN_EXCHANGE_FAILED")
}

func (p *deniedExchangeClient) ExchangeSIWCCode(_ context.Context, _, verifier, _, _, _ string) (*openai.TokenResponse, error) {
	p.flow = "siwc"
	return p.reject(verifier, "OPENAI_SIWC_TOKEN_FAILED")
}

func (p *deniedExchangeClient) reject(verifier, reason string) (*openai.TokenResponse, error) {
	p.calls++
	p.challenge = openai.GenerateCodeChallenge(verifier)
	return nil, gatewayprotocol.OpenAIAuthenticatedError(502, reason, "token exchange failed", 401, http.Header{
		"Retry-After": {"31"}, "Set-Cookie": {"private-cookie"},
	}, []byte(`{"error":{"type":"ip_not_authorized","message":"private-message"}}`))
}

func TestOpenAIAuthenticatedExchangeKeepsFlowAndRetryHint(t *testing.T) {
	client := &deniedExchangeClient{}
	oauth := openaiupstream.NewOpenAIOAuthService(nil, client)
	t.Cleanup(oauth.Stop)
	h := NewOpenAIOAuthHandler(oauth, nil, nil, nil)
	post := func(fn gin.HandlerFunc, input any) *httptest.ResponseRecorder {
		data, err := json.Marshal(input)
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/openai/test", strings.NewReader(string(data)))
		c.Request.Header.Set("Content-Type", "application/json")
		fn(c)
		return rec
	}
	var previousState, previousChallenge string
	for _, flow := range []string{"codex", "siwc"} {
		generated := post(h.GenerateAuthURL, map[string]string{"flow": flow})
		require.Equal(t, http.StatusOK, generated.Code)
		require.NotContains(t, generated.Body.String(), "code_verifier")
		u, err := url.Parse(gjson.GetBytes(generated.Body.Bytes(), "data.auth_url").Str)
		require.NoError(t, err)
		q := u.Query()
		require.Equal(t, "S256", q.Get("code_challenge_method"))
		require.NotEmpty(t, q.Get("state"))
		require.NotEqual(t, previousState, q.Get("state"))
		require.NotEqual(t, previousChallenge, q.Get("code_challenge"))
		previousState, previousChallenge = q.Get("state"), q.Get("code_challenge")
		input := OpenAIExchangeCodeRequest{
			SessionID: gjson.GetBytes(generated.Body.Bytes(), "data.session_id").Str,
			Code:      "private-code", State: "mismatched", ClientID: "oaiapp_issued",
		}
		before := client.calls
		mismatch := post(h.ExchangeCode, input)
		require.Equal(t, http.StatusBadRequest, mismatch.Code)
		require.Equal(t, "OPENAI_OAUTH_INVALID_STATE", gjson.GetBytes(mismatch.Body.Bytes(), "reason").Str)
		require.Equal(t, before, client.calls)
		input.State = q.Get("state")
		failure := post(h.ExchangeCode, input)
		require.Equal(t, before+1, client.calls)
		require.Equal(t, flow, client.flow)
		require.Equal(t, q.Get("code_challenge"), client.challenge)
		require.Equal(t, http.StatusBadGateway, failure.Code)
		require.Equal(t, "31", failure.Header().Get("Retry-After"))
		require.Empty(t, failure.Header().Get("Set-Cookie"))
		require.Equal(t, "ip_not_authorized", gjson.GetBytes(failure.Body.Bytes(), "metadata.upstream_error_code").Str)
		require.NotContains(t, failure.Body.String(), "private-")
	}
}

func TestOpenAIAuthenticatedErrorPreservesRetryAfter(t *testing.T) {
	err := gatewayprotocol.OpenAIAuthenticatedError(502, "OPENAI_OAUTH_TOKEN_REFRESH_FAILED", "refresh failed", 429,
		http.Header{"Retry-After": {"47"}, "Set-Cookie": {"private-cookie"}}, []byte(`{"error":{"code":"rate_limit_exceeded","message":"private-message"}}`))
	client := deniedAdminOAuthClient{err: err}
	oauth := openaiupstream.NewOpenAIOAuthService(nil, client)
	t.Cleanup(oauth.Stop)
	quota := &openAIQuotaWorkflowStub{queryErr: err, resetErr: err}
	h := &OpenAIOAuthHandler{openaiOAuthService: oauth, quotaService: quota}
	for path, handler := range map[string]gin.HandlerFunc{
		"refresh-token": h.RefreshToken, "query": h.QueryQuota, "refresh": h.RefreshQuota, "reset": h.ResetQuota,
	} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Params = gin.Params{{Key: "id", Value: "41"}}
			c.Request = httptest.NewRequest("POST", "/"+path, strings.NewReader(`{"refresh_token":"private-rt"}`))
			c.Request.Header.Set("Content-Type", "application/json")
			handler(c)
			require.Equal(t, http.StatusBadGateway, rec.Code)
			require.Equal(t, "47", rec.Header().Get("Retry-After"))
			require.Empty(t, rec.Header().Get("Set-Cookie"))
			require.Equal(t, "429", gjson.GetBytes(rec.Body.Bytes(), "metadata.upstream_status").String())
			require.Equal(t, "rate_limit_exceeded", gjson.GetBytes(rec.Body.Bytes(), "metadata.upstream_error_code").String())
			require.NotContains(t, rec.Body.String(), "private-")
		})
	}
	require.Equal(t, 1, quota.resetCalls)
	require.Equal(t, 2, quota.queryCalls)
}
