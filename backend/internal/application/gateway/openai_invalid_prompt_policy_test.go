package gateway

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const testOpenAIInvalidPromptPolicyBody = `{"error":{"message":"Invalid prompt: your prompt was flagged as potentially violating our usage policy. Please try again with a different prompt: https://platform.openai.com/docs/guides/reasoning#advice-on-prompting","type":"upstream_error"}}`

func TestOpenAIInvalidPromptPolicyErrorStopsAccountFailover(t *testing.T) {
	body := []byte(testOpenAIInvalidPromptPolicyBody)

	require.True(t, gatewayprotocol.IsOpenAIInvalidPromptPolicyError("", body))
	require.True(t, (&OpenAIGatewayService{}).shouldFailoverOpenAIUpstreamResponse(http.StatusBadGateway, "", body))

	failoverErr := gatewayprotocol.NewOpenAIUpstreamFailoverError(
		http.StatusBadGateway,
		http.Header{"X-Request-Id": []string{"req-invalid-prompt"}},
		body,
		"",
		true,
	)
	require.True(t, failoverErr.IsOpenAIInvalidPromptPolicyError())
	require.Equal(t, domain.GatewayFailureScopeRequest, failoverErr.Scope)
	require.Equal(t, domain.NextAccountStop, failoverErr.NextAccountAction)
	require.False(t, failoverErr.ShouldRetryNextAccount())
	require.False(t, failoverErr.RetryableOnSameAccount)
	require.False(t, failoverErr.ShouldReportAccountScheduleFailure())
	require.Equal(t, http.StatusBadRequest, failoverErr.ClientStatusCode)
	require.Equal(t, gatewayprotocol.OpenAIInvalidPromptPolicyClientMessage, failoverErr.ClientMessage)
}

func TestOpenAIInvalidPromptPolicyErrorDoesNotChangeAccountState(t *testing.T) {
	account := &domain.Account{
		ID:          31,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"auth_mode": domain.OpenAIAuthModeAgentIdentity},
	}
	repo := &accountTestAgentIdentityRepo{account: account}
	svc := &OpenAIGatewayService{accountRepo: repo}

	disabled := svc.handleOpenAIAccountUpstreamError(
		context.Background(),
		account,
		http.StatusBadGateway,
		http.Header{},
		[]byte(testOpenAIInvalidPromptPolicyBody),
	)

	require.False(t, disabled)
	require.Zero(t, repo.setErrorCalls)
	require.Equal(t, domain.StatusActive, account.Status)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestOpenAIInvalidPromptPolicyUpstream502StopsForwardWithoutDisablingAccount(t *testing.T) {

	key, privateKey := newTestAgentIdentityKey(t)
	account := &domain.Account{
		ID:          32,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{
			"auth_mode":          domain.OpenAIAuthModeAgentIdentity,
			"agent_runtime_id":   key.runtimeID,
			"agent_private_key":  privateKey,
			"task_id":            key.taskID,
			"chatgpt_account_id": "account-invalid-prompt",
		},
	}
	repo := &accountTestAgentIdentityRepo{account: account}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusBadGateway,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(testOpenAIInvalidPromptPolicyBody)),
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, accountRepo: repo, httpUpstream: upstream}
	body := []byte(`{"model":"gpt-5.4","instructions":"Reply OK","input":[],"stream":false}`)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))

	_, err := svc.Forward(context.Background(), c, account, body)

	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.True(t, failoverErr.IsOpenAIInvalidPromptPolicyError())
	require.False(t, failoverErr.ShouldRetryNextAccount())
	require.Zero(t, repo.setErrorCalls)
	require.Equal(t, domain.StatusActive, account.Status)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}
