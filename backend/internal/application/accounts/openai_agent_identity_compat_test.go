package accounts

import (
	bytes "bytes"
	context "context"
	io "io"
	http "net/http"
	httptest "net/http/httptest"
	strings "strings"
	testing "testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	testutil "github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	gin "github.com/gin-gonic/gin"
	require "github.com/stretchr/testify/require"
)

func TestAccountTestServiceOpenAICompactAgentIdentityUsesFreshAssertion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	key, privateKey := newTestAgentIdentityKey(t)
	account := domain.Account{
		ID:          21,
		Name:        "agent-identity",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{
			"auth_mode":                  domain.OpenAIAuthModeAgentIdentity,
			"agent_runtime_id":           key.runtimeID,
			"agent_private_key":          privateKey,
			"task_id":                    key.taskID,
			"chatgpt_account_id":         "account-agent-test",
			"chatgpt_account_is_fedramp": true,
		},
	}
	repo := &snapshotUpdateAccountRepo{stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []domain.Account{account}}}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader("data: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"compaction\"}}\n\ndata: [DONE]\n\n")),
	}}
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/21/test", bytes.NewReader(nil))

	require.NoError(t, svc.TestAccountConnection(c, account.ID, "gpt-5.4", "", gatewaycore.AccountTestModeCompact))
	require.Equal(t, "AgentAssertion", strings.SplitN(upstream.LastReq.Header.Get("Authorization"), " ", 2)[0])
	require.Equal(t, "account-agent-test", upstream.LastReq.Header.Get("chatgpt-account-id"))
	require.Equal(t, "true", upstream.LastReq.Header.Get("x-openai-fedramp"))
	require.NotContains(t, upstream.LastReq.Header.Get("Authorization"), privateKey)
}

func TestAccountTestServiceOpenAICompactAgentIdentityRecoversInvalidTaskOnce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	key, privateKey := newTestAgentIdentityKey(t)
	account := &domain.Account{
		ID:          22,
		Name:        "agent-identity-recovery",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{
			"auth_mode":          domain.OpenAIAuthModeAgentIdentity,
			"agent_runtime_id":   key.runtimeID,
			"agent_private_key":  privateKey,
			"task_id":            "task-compact-old",
			"chatgpt_account_id": "account-agent-compact-recovery",
		},
	}
	repo := &accountTestAgentIdentityRepo{account: account}
	registerCalls := 0
	registerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		registerCalls++
		_, _ = io.WriteString(w, `{"task_id":"task-compact-new"}`)
	}))
	defer registerServer.Close()
	oldBase := openaiupstream.OpenAIAgentIdentityAuthAPIBaseURL
	openaiupstream.OpenAIAgentIdentityAuthAPIBaseURL = registerServer.URL
	t.Cleanup(func() { openaiupstream.OpenAIAgentIdentityAuthAPIBaseURL = oldBase })

	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		{StatusCode: http.StatusUnauthorized, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"invalid_task_id"}}`))},
		{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"compaction\"}}\n\ndata: [DONE]\n\n"))},
	}}
	invalidator := &agentIdentityWSInvalidationRecorder{}
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, agentIdentityWS: invalidator}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/22/test", bytes.NewReader(nil))

	require.NoError(t, svc.TestAccountConnection(c, account.ID, "gpt-5.4", "", gatewaycore.AccountTestModeCompact))
	require.Equal(t, 1, registerCalls)
	require.Len(t, upstream.Requests, 2)
	require.Equal(t, "task-compact-new", account.GetCredential("task_id"))
	require.Equal(t, 0, repo.setErrorCalls)
	require.Equal(t, []int64{account.ID}, invalidator.accountIDs)
}

func TestAccountTestServiceOpenAICompactAgentIdentityBuildFailureSetsError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	account := &domain.Account{
		ID:          23,
		Name:        "agent-identity-invalid",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{
			"auth_mode":          domain.OpenAIAuthModeAgentIdentity,
			"agent_runtime_id":   "runtime-invalid",
			"task_id":            "task-invalid",
			"chatgpt_account_id": "account-agent-invalid",
		},
	}
	repo := &accountTestAgentIdentityRepo{account: account}
	svc := &AccountTestService{accountRepo: repo, cfg: &config.Config{}}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/23/test", bytes.NewReader(nil))

	err := svc.TestAccountConnection(c, account.ID, "gpt-5.4", "", gatewaycore.AccountTestModeCompact)

	require.Error(t, err)
	require.Equal(t, 1, repo.setErrorCalls)
	require.Equal(t, account.ID, repo.lastSetErrorID)
	require.Contains(t, repo.lastSetErrorMessage, "private key is missing")
	require.Equal(t, domain.StatusError, account.Status)
}

type agentIdentityWSInvalidationRecorder struct {
	accountIDs []int64
}

func (r *agentIdentityWSInvalidationRecorder) InvalidateAgentIdentityWSConnections(accountID int64) {
	r.accountIDs = append(r.accountIDs, accountID)
}

type accountTestAgentIdentityRepo struct {
	ports.AccountRepository
	account             *domain.Account
	setErrorCalls       int
	lastSetErrorID      int64
	lastSetErrorMessage string
}

func (r *accountTestAgentIdentityRepo) GetByID(_ context.Context, _ int64) (*domain.Account, error) {
	return r.account, nil
}

func (r *accountTestAgentIdentityRepo) UpdateCredentials(_ context.Context, _ int64, credentials map[string]any) error {
	r.account.Credentials = credentials
	return nil
}

func (r *accountTestAgentIdentityRepo) UpdateExtra(_ context.Context, _ int64, _ map[string]any) error {
	return nil
}

func (r *accountTestAgentIdentityRepo) SetError(_ context.Context, id int64, message string) error {
	r.setErrorCalls++
	r.lastSetErrorID = id
	r.lastSetErrorMessage = message
	return nil
}
