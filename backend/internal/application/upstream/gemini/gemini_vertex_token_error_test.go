//go:build unit

package gemini

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	vertexupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/vertex"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const vertexAccountNotFoundTokenBody = `{"error":"invalid_grant","error_description":"Invalid grant: account not found"}`

func newVertexTokenTestAccount(t *testing.T) *domain.Account {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)})
	saJSON, err := json.Marshal(map[string]string{
		"type":           "service_account",
		"project_id":     "proj-1",
		"private_key_id": "kid-1",
		"private_key":    string(pemBytes),
		"client_email":   "svc@proj-1.iam.gserviceaccount.com",
	})
	require.NoError(t, err)
	return &domain.Account{
		ID:       820,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeServiceAccount,
		Credentials: map[string]any{
			"service_account_json": string(saJSON),
			"project_id":           "proj-1",
			"location":             "global",
		},
	}
}

func useVertexTokenEndpoint(t *testing.T, status int, body string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	original := domain.VertexServiceAccountTokenURL
	domain.VertexServiceAccountTokenURL = server.URL
	t.Cleanup(func() { domain.VertexServiceAccountTokenURL = original })
}

func newVertexTokenErrorService() (*GeminiMessagesCompatService, *geminiCompatHTTPUpstreamStub, *testutil.ErrorPolicyRepoStub) {
	repo := &testutil.ErrorPolicyRepoStub{}
	httpStub := &geminiCompatHTTPUpstreamStub{}
	svc := &GeminiMessagesCompatService{
		accountRepo:      repo,
		httpUpstream:     httpStub,
		tokenProvider:    NewGeminiTokenProvider(repo, nil, nil),
		rateLimitService: appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil),
		cfg:              &config.Config{},
	}
	return svc, httpStub, repo
}

func requireVertexAccountNotFoundHandled(t *testing.T, c *gin.Context, err error, httpStub *geminiCompatHTTPUpstreamStub, repo *testutil.ErrorPolicyRepoStub) {
	t.Helper()
	var failoverErr *domain.UpstreamFailoverError
	require.True(t, errors.As(err, &failoverErr), "SA 不存在应换号，got %T: %v", err, err)
	require.Equal(t, http.StatusUnauthorized, failoverErr.StatusCode)
	require.Equal(t, string(geminiVertexCredentialFailoverBody), string(failoverErr.ResponseBody))
	require.True(t, failoverErr.ShouldRetryNextAccount())
	require.False(t, failoverErr.RetryableOnSameAccount)

	require.Equal(t, 1, repo.SetErrCalls, "SA 不存在应把账号置为 error")
	require.Equal(t, "Service account token rejected (400): Invalid grant: account not found", repo.LastErrorMsg)
	require.Zero(t, httpStub.calls, "换不到 token 时不应发出上游请求")
	require.False(t, c.Writer.Written(), "换号场景不应写客户端响应")

	raw, ok := c.Get(ops.OpsUpstreamErrorsKey)
	require.True(t, ok, "应记录 ops 上游错误事件")
	events := raw.([]*domain.OpsUpstreamErrorEvent)
	require.Len(t, events, 1)
	require.Equal(t, "failover", events[0].Kind)
	require.Equal(t, int64(820), events[0].AccountID)
	require.Equal(t, string(domain.GatewayFailureStageAccountAuth), events[0].Stage)
	require.Equal(t, string(domain.GatewayFailureScopeAccount), events[0].Scope)
	require.Equal(t, string(vertexServiceAccountNotFoundReason), events[0].Reason)
	require.Zero(t, events[0].UpstreamStatusCode, "换 token 失败不占用上游状态码")
	require.Contains(t, events[0].Message, "service account token request returned 400: Invalid grant: account not found")
}

func TestExchangeVertexServiceAccountToken_AccountNotFoundIsRecognized(t *testing.T) {
	useVertexTokenEndpoint(t, http.StatusBadRequest, vertexAccountNotFoundTokenBody)
	key, err := domain.ParseVertexServiceAccountKey(newVertexTokenTestAccount(t))
	require.NoError(t, err)

	_, _, err = vertexupstream.ExchangeVertexServiceAccountToken(testutil.ContextWithTestTimeout(t), key, "")

	require.EqualError(t, err, "service account token request returned 400: Invalid grant: account not found")
	tokenErr, ok := vertexupstream.VertexServiceAccountNotFoundError(fmt.Errorf("build request: %w", err))
	require.True(t, ok)
	require.Equal(t, "invalid_grant", tokenErr.Code)
	require.Equal(t, "Invalid grant: account not found", tokenErr.Description)
}

func TestVertexServiceAccountNotFoundError_OnlyMatchesAccountNotFound(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"other_invalid_grant", &vertexupstream.VertexTokenRequestError{StatusCode: 400, Code: "invalid_grant", Description: "Invalid JWT Signature."}},
		{"not_400", &vertexupstream.VertexTokenRequestError{StatusCode: 401, Code: "invalid_grant", Description: "Invalid grant: account not found"}},
		{"other_code", &vertexupstream.VertexTokenRequestError{StatusCode: 400, Code: "invalid_request", Description: "Invalid grant: account not found"}},
		{"server_error", &vertexupstream.VertexTokenRequestError{StatusCode: 500, Message: "backend error"}},
		{"plain_error", errors.New("service account token request returned 400: Invalid grant: account not found")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := vertexupstream.VertexServiceAccountNotFoundError(tt.err)
			require.False(t, ok)
		})
	}
}

func TestGeminiForwardNative_VertexServiceAccountNotFoundDisablesAndFailsOver(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useVertexTokenEndpoint(t, http.StatusBadRequest, vertexAccountNotFoundTokenBody)
	svc, httpStub, repo := newVertexTokenErrorService()
	c, _ := newGeminiNativeTestContext(t)

	result, err := svc.ForwardNative(context.Background(), c, newVertexTokenTestAccount(t),
		"gemini-3.8-flash", "streamGenerateContent", true, []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))

	require.Nil(t, result)
	requireVertexAccountNotFoundHandled(t, c, err, httpStub, repo)
}

func TestGeminiForward_VertexServiceAccountNotFoundDisablesAndFailsOver(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useVertexTokenEndpoint(t, http.StatusBadRequest, vertexAccountNotFoundTokenBody)
	svc, httpStub, repo := newVertexTokenErrorService()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"gemini-3.8-flash","max_tokens":16,"messages":[{"role":"user","content":"hello"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))

	result, err := svc.Forward(context.Background(), c, newVertexTokenTestAccount(t), body)

	require.Nil(t, result)
	requireVertexAccountNotFoundHandled(t, c, err, httpStub, repo)
}

func TestGeminiForwardAsChatCompletions_VertexServiceAccountNotFoundDisablesAndFailsOver(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useVertexTokenEndpoint(t, http.StatusBadRequest, vertexAccountNotFoundTokenBody)
	svc, httpStub, repo := newVertexTokenErrorService()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"gemini-3.8-flash","messages":[{"role":"user","content":"hi"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, newVertexTokenTestAccount(t), body)

	require.Nil(t, result)
	requireVertexAccountNotFoundHandled(t, c, err, httpStub, repo)
}

func TestGeminiForwardNative_OtherVertexTokenErrorKeepsAccountState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useVertexTokenEndpoint(t, http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`)
	svc, httpStub, repo := newVertexTokenErrorService()
	c, rec := newGeminiNativeTestContext(t)

	result, err := svc.ForwardNative(context.Background(), c, newVertexTokenTestAccount(t),
		"gemini-3.8-flash", "generateContent", false, []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))

	require.Nil(t, result)
	require.Error(t, err)
	var failoverErr *domain.UpstreamFailoverError
	require.False(t, errors.As(err, &failoverErr), "未识别的换 token 失败不换号")
	require.Zero(t, repo.SetErrCalls, "未识别的换 token 失败不改账号状态")
	require.Zero(t, httpStub.calls)
	require.Equal(t, http.StatusBadGateway, rec.Code)
	require.True(t, strings.Contains(rec.Body.String(), "Invalid JWT Signature."))
}
