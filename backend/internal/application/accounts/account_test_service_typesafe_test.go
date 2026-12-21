package accounts

import (
	json "encoding/json"
	io "io"
	http "net/http"
	httptest "net/http/httptest"
	strings "strings"
	testing "testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	typesafe "github.com/DR-lin-eng/sub2api-no2api/internal/modules/typesafe"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	gin "github.com/gin-gonic/gin"
	require "github.com/stretchr/testify/require"
)

func newTypeSafeAccountTestFixture(t *testing.T, status int, responseBody string) (*AccountTestService, *systemOnePolicyAccountRepo, *[]*http.Request, *gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	account := &domain.Account{ID: 31, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "ts-secret"}}
	repo := &systemOnePolicyAccountRepo{account: account}
	var requests []*http.Request
	upstream := &systemOneHTTPUpstream{do: func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req)
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(responseBody))}, nil
	}}
	svc := &AccountTestService{
		accountRepo:  repo,
		httpUpstream: upstream,
		cfg:          &config.Config{},
	}
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/31/test", nil)
	return svc, repo, &requests, c, rec
}

func TestTypeSafeAccountTestSendsNativeSystemOneRequest(t *testing.T) {
	svc, repo, requests, c, rec := newTypeSafeAccountTestFixture(t, http.StatusOK, `{"model":"jev-1.13.0","answers":{"connection_test":{"type":"noul"}},"usage":{"input_tokens":9}}`)

	// Legacy clients may still supply a Claude default on an unconfigured account.
	require.NoError(t, svc.TestAccountConnection(c, 31, "claude-sonnet-4-5", "", gatewaycore.AccountTestModeDefault))

	require.Len(t, *requests, 1)
	req := (*requests)[0]
	require.Equal(t, typesafe.DefaultBaseURL+typesafe.SystemOnePath, req.URL.String())
	require.Equal(t, "Bearer ts-secret", req.Header.Get("Authorization"))
	require.Empty(t, req.Header.Get("x-api-key"))
	body, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	model, err := typesafe.ValidateSystemOneRequest(body)
	require.NoError(t, err)
	require.Equal(t, typesafe.JevLatestModel, model)

	output := rec.Body.String()
	require.Contains(t, output, `"type":"test_start"`)
	require.Contains(t, output, `"model":"jev-latest"`)
	require.Contains(t, output, `"type":"test_complete"`)
	require.Contains(t, output, "jev-1.13.0")
	require.Zero(t, repo.errorCalls)
}

func TestTypeSafeAccountTestAppliesAccountModelMapping(t *testing.T) {
	svc, repo, requests, c, rec := newTypeSafeAccountTestFixture(t, http.StatusOK, `{"answers":{"connection_test":{"type":"noul"}}}`)
	repo.account.Credentials["model_mapping"] = map[string]any{"jev-latest": "decision-model-preview"}

	require.NoError(t, svc.TestAccountConnection(c, 31, "ignored-client-model", "custom state", gatewaycore.AccountTestModeDefault))
	require.Len(t, *requests, 1)
	body, err := io.ReadAll((*requests)[0].Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"decision-model-preview","state":"custom state","questions":{"connection_test":{"type":"noul","instructions":"Is this text a connection test?"}}}`, string(body))
	require.Contains(t, rec.Body.String(), `"type":"test_start","model":"decision-model-preview"`)
}

func TestTypeSafeAccountTestMarksRejectedKey(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			svc, repo, _, c, rec := newTypeSafeAccountTestFixture(t, status, `{"detail":"invalid key"}`)
			require.Error(t, svc.TestAccountConnection(c, 31, "", "", gatewaycore.AccountTestModeDefault))
			require.Equal(t, 1, repo.errorCalls)
			responseText, errMsg := parseTestSSEOutput(rec.Body.String())
			require.Empty(t, responseText)
			require.Contains(t, errMsg, "API returned")
		})
	}
}

func TestTypeSafeAccountTestTransientFailureKeepsAccountState(t *testing.T) {
	svc, repo, _, c, _ := newTypeSafeAccountTestFixture(t, http.StatusServiceUnavailable, `{"detail":"busy"}`)
	require.Error(t, svc.TestAccountConnection(c, 31, "", "", gatewaycore.AccountTestModeDefault))
	require.Zero(t, repo.errorCalls)
}

func TestTypeSafeAccountTestUsesPromptAsState(t *testing.T) {
	svc, _, requests, c, _ := newTypeSafeAccountTestFixture(t, http.StatusOK, `{"answers":{}}`)
	require.NoError(t, svc.TestAccountConnection(c, 31, "", "custom state", gatewaycore.AccountTestModeDefault))
	body, err := io.ReadAll((*requests)[0].Body)
	require.NoError(t, err)
	var payload struct {
		State string `json:"state"`
	}
	require.NoError(t, json.Unmarshal(body, &payload))
	require.Equal(t, "custom state", payload.State)
}

func TestSystemOneAccountTestHonorsDecisionAlias(t *testing.T) {
	for _, pair := range []struct{ platform, model string }{{"typesafe", "jev-1.16.0"}, {"ollama_cloud", "clef-2"}} {
		svc, repo, requests, c, _ := newTypeSafeAccountTestFixture(t, http.StatusOK, `{"answers":{}}`)
		repo.account.Platform = pair.platform
		repo.account.Credentials["model_mapping"] = map[string]any{"alias": pair.model}
		require.NoError(t, svc.TestAccountConnection(c, 31, "alias", "", gatewaycore.AccountTestModeDefault))
		require.Len(t, *requests, 1)
		req := (*requests)[0]
		require.Equal(t, "/v1/systemone", req.URL.Path)
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		model, err := typesafe.ValidateSystemOneRequest(body)
		require.NoError(t, err)
		require.Equal(t, pair.model, model)
	}
}
