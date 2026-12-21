package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/typesafe"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestForwardSystemOneForwardsNativeProtocolAndUsage(t *testing.T) {
	requestBody := []byte(`{"model":"jev-latest","state":{"text":"sample"},"questions":{"q":{"type":"choice","instructions":"Pick","criteria":{"a":"A","b":"B"}}}}`)
	responseBody := []byte(`{"model":"jev-1.13.0","answers":{"q":{"type":"choice","choice":"a"}},"usage":{"input_tokens":123,"output_tokens":7},"provider_extension":{"kept":true}}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, typesafeSystemOnePathForTest, r.URL.Path)
		require.Equal(t, "Bearer ts-secret", r.Header.Get("Authorization"))
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		got, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, requestBody, got)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("x-request-id", "req-jev")
		_, err = w.Write(responseBody)
		require.NoError(t, err)
	}))
	defer server.Close()

	svc := newSystemOneTestService(&systemOneHTTPUpstream{do: server.Client().Do})
	account := &domain.Account{ID: 7, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": server.URL, "api_key": "ts-secret"}}
	result, err := svc.ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, requestBody, SystemOneRequest{Model: typesafe.JevLatestModel})
	require.NoError(t, err)
	require.Equal(t, responseBody, result.Body)
	require.Equal(t, http.StatusOK, result.StatusCode)
	require.Equal(t, "application/json; charset=utf-8", result.ContentType)
	require.Equal(t, "req-jev", result.RequestID)
	require.Equal(t, "jev-latest", result.Model)
	require.Equal(t, "jev-1.13.0", result.UpstreamResponseModel)
	require.Equal(t, 123, result.Usage.InputTokens)
	require.Equal(t, 7, result.Usage.OutputTokens)
}

func TestForwardSystemOneAppliesAccountModelMapping(t *testing.T) {
	const requestBody = `{"model":"jev-latest","state":{"model":"sample"},"questions":{"q":{"type":"noul","instructions":"Evaluate the sample"}},"stream":false}`
	const mappedBody = `{"model":"decision-model-preview","state":{"model":"sample"},"questions":{"q":{"type":"noul","instructions":"Evaluate the sample"}},"stream":false}`
	const responseBody = `{"model":"decision-model-2026-10","answers":{"q":{"type":"noul"}},"usage":{"input_tokens":12,"output_tokens":2}}`
	var sentBody []byte
	upstream := &systemOneHTTPUpstream{do: func(req *http.Request) (*http.Response, error) {
		var err error
		sentBody, err = io.ReadAll(req.Body)
		require.NoError(t, err)
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(responseBody))}, nil
	}}
	svc := newSystemOneTestService(upstream)
	svc.billingService = nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(&config.Config{}, nil))
	account := &domain.Account{ID: 7, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"base_url":      "http://typesafe.test",
		"api_key":       "ts-fixture",
		"model_mapping": map[string]any{"jev-latest": "decision-model-preview"},
	}}
	c := newSystemOneTestContext()
	body := []byte(requestBody)
	result, err := svc.ForwardSystemOne(context.Background(), c, account, body, SystemOneRequest{Model: typesafe.JevLatestModel})
	require.NoError(t, err)
	require.JSONEq(t, mappedBody, string(sentBody))
	require.Equal(t, requestBody, string(body))
	require.Equal(t, typesafe.JevLatestModel, result.Model)
	require.Equal(t, "decision-model-preview", result.UpstreamModel)
	require.Equal(t, typesafe.JevLatestModel, appbilling.ForwardResultBillingModel(result.Model, result.UpstreamModel))
	require.Equal(t, "decision-model-2026-10", result.UpstreamResponseModel)
	require.Equal(t, []byte(responseBody), result.Body)

}

func TestForwardSystemOneAllowsSuccessfulResponseWithoutModel(t *testing.T) {
	responseBody := []byte(`{"answers":{"q":{"type":"noul","answer":"ok"}},"usage":{"input_tokens":12}}`)
	upstream := &systemOneHTTPUpstream{do: func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(responseBody)))}, nil
	}}
	svc := newSystemOneTestService(upstream)
	account := &domain.Account{ID: 11, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://typesafe.test", "api_key": "ts-secret"}}

	result, err := svc.ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
	require.NoError(t, err)
	require.Equal(t, responseBody, result.Body)
	require.Empty(t, result.UpstreamResponseModel)
	require.Equal(t, 12, result.Usage.InputTokens)
}

const typesafeSystemOnePathForTest = "/v1/systemone"

func TestForwardSystemOneSchemaConformancePassthrough(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"omitted noul instructions", `{"model":"jev-latest","state":"sample","questions":{"q":{"type":"noul","extension":{"kept":true}}}}`},
		{"nullable noul fields", `{"model":"jev-latest","state":"sample","questions":{"q":{"type":"noul","instructions":null,"criteria":null}}}`},
		{"structured noul descriptions", `{"model":"jev-latest","state":"sample","questions":{"q":{"type":"noul","criteria":{"true":{"reason":"Yes"},"false":["No",null]}}}}`},
		{"object choice description", `{"model":"jev-latest","state":"sample","questions":{"q":{"type":"choice","criteria":{"a":{"description":"A","extra":null}}}}}`},
		{"array choice description", `{"model":"jev-latest","state":"sample","questions":{"q":{"type":"choice","instructions":null,"criteria":{"a":["A",null],"b":null}}}}`},
		{"empty choice criteria", `{"model":"jev-latest","state":"sample","questions":{"q":{"type":"choice","criteria":{}}}}`},
		{"one-level score", `{"model":"jev-latest","state":"sample","questions":{"q":{"type":"score","criteria":["only"]}}}`},
		{"object score level", `{"model":"jev-latest","state":"sample","questions":{"q":{"type":"score","instructions":null,"criteria":[{"description":"only","extra":null}]}}}`},
		{"array score level", `{"model":"jev-latest","state":"sample","questions":{"q":{"type":"score","criteria":[["only",null]]}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requestBody := []byte(tc.body)
			_, err := typesafe.ValidateSystemOneRequest(requestBody)
			require.NoError(t, err)
			responseBody := []byte(`{"answers":{},"usage":{"input_tokens":12}}`)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, "/v1/systemone", r.URL.Path)
				require.Equal(t, "Bearer ts-mock-key", r.Header.Get("Authorization"))
				got, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.Equal(t, requestBody, got)
				w.Header().Set("Content-Type", "application/json")
				_, err = w.Write(responseBody)
				require.NoError(t, err)
			}))
			defer server.Close()

			svc := newSystemOneTestService(&systemOneHTTPUpstream{do: server.Client().Do})
			account := &domain.Account{ID: 12, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": server.URL, "api_key": "ts-mock-key"}}
			result, err := svc.ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, requestBody, SystemOneRequest{Model: typesafe.JevLatestModel})
			require.NoError(t, err)
			require.Equal(t, responseBody, result.Body)
			require.Equal(t, 12, result.Usage.InputTokens)
		})
	}
}

func TestForwardSystemOneErrorPolicy(t *testing.T) {
	for _, status := range []int{400, 422, 401, 429, 529, 500, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			upstream := &systemOneHTTPUpstream{do: func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("private upstream body ts-secret"))}, nil
			}}
			svc := newSystemOneTestService(upstream)
			account := &domain.Account{ID: 8, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://typesafe.test", "api_key": "ts-secret"}}
			result, err := svc.ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, []byte(`{"private":"request"}`), SystemOneRequest{Model: typesafe.JevLatestModel})
			require.Nil(t, result)
			require.Error(t, err)
			require.NotContains(t, err.Error(), "private")
			require.NotContains(t, err.Error(), "ts-secret")
			if status == 400 || status == 422 {
				var upstreamErr *SystemOneUpstreamError
				require.ErrorAs(t, err, &upstreamErr)
				require.Equal(t, status, upstreamErr.StatusCode)
				return
			}
			var failoverErr *domain.UpstreamFailoverError
			require.ErrorAs(t, err, &failoverErr)
			require.True(t, failoverErr.ShouldRetryNextAccount())
			if status == http.StatusUnauthorized {
				require.Equal(t, domain.GatewayFailureStageAccountAuth, failoverErr.Stage)
				require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
				require.Equal(t, SystemOneCredentialRejectedReason, failoverErr.Reason)
			}
		})
	}
}

func TestForwardSystemOneAppliesExistingAccountStatePolicy(t *testing.T) {
	for _, tc := range []struct {
		name            string
		status          int
		wantRateLimited int
		wantOverloaded  int
		wantError       int
	}{
		{name: "unauthorized", status: http.StatusUnauthorized, wantError: 1},
		{name: "rate limited", status: http.StatusTooManyRequests, wantRateLimited: 1},
		{name: "overloaded", status: 529, wantOverloaded: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &domain.Account{ID: 10, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://typesafe.test", "api_key": "ts-secret"}}
			repo := &systemOnePolicyAccountRepo{account: account}
			upstream := &systemOneHTTPUpstream{do: func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":"private"}`))}, nil
			}}
			svc := newSystemOneTestService(upstream)
			svc.rateLimitService = nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil))

			_, err := svc.ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
			require.Error(t, err)
			require.Equal(t, tc.wantRateLimited, repo.rateLimitedCalls)
			require.Equal(t, tc.wantOverloaded, repo.overloadedCalls)
			require.Equal(t, tc.wantError, repo.errorCalls)
		})
	}
}

func TestForwardSystemOneTransportAndTimeoutFailOver(t *testing.T) {
	for _, transportErr := range []error{errors.New("network unavailable"), context.DeadlineExceeded} {
		upstream := &systemOneHTTPUpstream{do: func(*http.Request) (*http.Response, error) { return nil, transportErr }}
		svc := newSystemOneTestService(upstream)
		account := &domain.Account{ID: 9, Name: "jev", Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://typesafe.test", "api_key": "ts-secret"}}
		_, err := svc.ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
	}
}

func newSystemOneStatusUpstream(status int, body string) *systemOneHTTPUpstream {
	return &systemOneHTTPUpstream{do: func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{"X-Request-Id": []string{"req-err"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}}
}

func systemOneOpsEvents(t *testing.T, c *gin.Context) []*domain.OpsUpstreamErrorEvent {
	t.Helper()
	raw, ok := c.Get(domain.OpsUpstreamErrorsKey)
	require.True(t, ok)
	events, ok := raw.([]*domain.OpsUpstreamErrorEvent)
	require.True(t, ok)
	return events
}

func TestForwardSystemOneRequestErrorsNeverTouchAccountState(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			// Even a custom error-code rule must not let client input disable the account.
			account := &domain.Account{ID: 21, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
				"base_url": "http://typesafe.test", "api_key": "ts-secret",
				"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(status)},
			}}
			repo := &systemOnePolicyAccountRepo{account: account}
			svc := newSystemOneTestService(newSystemOneStatusUpstream(status, `{"detail":"bad question"}`))
			svc.rateLimitService = nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil))
			c := newSystemOneTestContext()

			_, err := svc.ForwardSystemOne(context.Background(), c, account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
			var upstreamErr *SystemOneUpstreamError
			require.ErrorAs(t, err, &upstreamErr)
			require.Equal(t, status, upstreamErr.StatusCode)
			require.Zero(t, repo.errorCalls+repo.rateLimitedCalls+repo.overloadedCalls)
			events := systemOneOpsEvents(t, c)
			require.Len(t, events, 1)
			require.Equal(t, "http_error", events[0].Kind)
			require.Equal(t, status, events[0].UpstreamStatusCode)
			require.Equal(t, "req-err", events[0].UpstreamRequestID)
		})
	}
}

func TestForwardSystemOneAccountLevelFailuresFailOver(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		wantError int
	}{
		{name: "payment required", status: http.StatusPaymentRequired, wantError: 1},
		{name: "forbidden", status: http.StatusForbidden, wantError: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &domain.Account{ID: 22, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://typesafe.test", "api_key": "ts-secret"}}
			repo := &systemOnePolicyAccountRepo{account: account}
			svc := newSystemOneTestService(newSystemOneStatusUpstream(tc.status, `{"detail":"account problem"}`))
			svc.rateLimitService = nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil))
			c := newSystemOneTestContext()

			_, err := svc.ForwardSystemOne(context.Background(), c, account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
			var failoverErr *domain.UpstreamFailoverError
			require.ErrorAs(t, err, &failoverErr)
			require.True(t, failoverErr.ShouldRetryNextAccount())
			require.Equal(t, tc.status, failoverErr.StatusCode)
			require.Equal(t, tc.wantError, repo.errorCalls)
			require.Equal(t, "failover", systemOneOpsEvents(t, c)[0].Kind)
		})
	}
}

func TestForwardSystemOneHonorsCustomErrorCodes(t *testing.T) {
	account := &domain.Account{ID: 23, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"base_url": "http://typesafe.test", "api_key": "ts-secret",
		"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(http.StatusNotFound)},
	}}
	repo := &systemOnePolicyAccountRepo{account: account}
	svc := newSystemOneTestService(newSystemOneStatusUpstream(http.StatusNotFound, `{"detail":"missing"}`))
	svc.rateLimitService = nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil))

	_, err := svc.ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, 1, repo.errorCalls)
}

func TestForwardSystemOneUnhandledStatusDoesNotFailOver(t *testing.T) {
	account := &domain.Account{ID: 24, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://typesafe.test", "api_key": "ts-secret"}}
	repo := &systemOnePolicyAccountRepo{account: account}
	svc := newSystemOneTestService(newSystemOneStatusUpstream(http.StatusConflict, `{"detail":"conflict"}`))
	svc.rateLimitService = nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil))

	_, err := svc.ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
	var upstreamErr *SystemOneUpstreamError
	require.ErrorAs(t, err, &upstreamErr)
	require.Equal(t, http.StatusConflict, upstreamErr.StatusCode)
	require.Zero(t, repo.errorCalls)
}

func TestForwardSystemOneNormalizesResponseContentType(t *testing.T) {
	for _, tc := range []struct{ upstream, want string }{
		{"application/json; charset=utf-8", "application/json; charset=utf-8"},
		{"application/problem+json", "application/problem+json"},
		{"text/html; charset=utf-8", "application/json"},
		{"", "application/json"},
		{"not a media type;;", "application/json"},
	} {
		upstream := &systemOneHTTPUpstream{do: func(*http.Request) (*http.Response, error) {
			header := make(http.Header)
			if tc.upstream != "" {
				header.Set("Content-Type", tc.upstream)
			}
			return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader(`{"answers":{}}`))}, nil
		}}
		account := &domain.Account{ID: 25, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://typesafe.test", "api_key": "ts-secret"}}
		result, err := newSystemOneTestService(upstream).ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
		require.NoError(t, err)
		require.Equal(t, tc.want, result.ContentType, tc.upstream)
	}
}

func TestForwardSystemOneRejectsOversizedResponse(t *testing.T) {
	oversized := `{"pad":"` + strings.Repeat("a", typesafe.MaxSystemOneResponseBytes) + `"}`
	upstream := &systemOneHTTPUpstream{do: func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(oversized))}, nil
	}}
	account := &domain.Account{ID: 26, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://typesafe.test", "api_key": "ts-secret"}}
	c := newSystemOneTestContext()
	_, err := newSystemOneTestService(upstream).ForwardSystemOne(context.Background(), c, account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
	require.ErrorIs(t, err, typesafe.ErrSystemOneResponseTooLarge)
	events := systemOneOpsEvents(t, c)
	require.Len(t, events, 1)
	require.Equal(t, "response_error", events[0].Kind)
	require.Equal(t, http.StatusOK, events[0].UpstreamStatusCode)
}

func TestForwardSystemOneBillsLenientUsageShapes(t *testing.T) {
	upstream := &systemOneHTTPUpstream{do: func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"answers":{},"usage":{"input_tokens":"21","output_tokens":1.0}}`))}, nil
	}}
	account := &domain.Account{ID: 27, Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://typesafe.test", "api_key": "ts-secret"}}
	result, err := newSystemOneTestService(upstream).ForwardSystemOne(context.Background(), newSystemOneTestContext(), account, []byte(`{}`), SystemOneRequest{Model: typesafe.JevLatestModel})
	require.NoError(t, err)
	require.Equal(t, 21, result.Usage.InputTokens)
	require.Equal(t, 1, result.Usage.OutputTokens)
}

func TestTypeSafeAccountBaseURLNeverFallsBackToAnthropic(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "ts-secret"}}
	require.Equal(t, typesafe.DefaultBaseURL, account.GetBaseURL())
	require.Equal(t, typesafe.DefaultBaseURL, account.GetTypeSafeBaseURL())
	for raw, want := range map[string]string{
		"https://api.typesafe.ai/v1":      "https://api.typesafe.ai",
		"https://api.typesafe.ai/V1/":     "https://api.typesafe.ai",
		"https://proxy.example/typesafe/": "https://proxy.example/typesafe",
		"https://proxy.example/apiv1":     "https://proxy.example/apiv1",
		" https://proxy.example/x/v1/ ":   "https://proxy.example/x",
		"/v1":                             typesafe.DefaultBaseURL,
	} {
		withBase := &domain.Account{Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": raw}}
		require.Equal(t, want, withBase.GetTypeSafeBaseURL(), raw)
	}
	anthropic := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk"}}
	require.Equal(t, "https://api.anthropic.com", anthropic.GetBaseURL())
}

func TestTypeSafeModelsListCandidates(t *testing.T) {
	require.Equal(t, []string{typesafe.JevLatestModel}, approuting.DefaultModelsListCandidateIDs(domain.PlatformTypeSafe))
	require.NotContains(t, approuting.CompositeDefaultModelsListCandidateIDs(), typesafe.JevLatestModel)
}

type systemOneHTTPUpstream struct {
	do func(*http.Request) (*http.Response, error)
}

func (u *systemOneHTTPUpstream) DoWithTLS(req *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.do(req)
}

func (u *systemOneHTTPUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.do(req)
}

func newSystemOneTestService(upstream ports.HTTPUpstream) *GatewayService {
	return &GatewayService{
		billingService: appbilling.NewBillingService(&config.Config{}, nil),
		cfg:            &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{AllowInsecureHTTP: true}}},
		httpUpstream:   upstream,
	}
}

func newSystemOneTestContext() *gin.Context {

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/systemone", nil)
	return c
}

type systemOnePolicyAccountRepo struct {
	ports.AccountRepository
	account          *domain.Account
	rateLimitedCalls int
	overloadedCalls  int
	errorCalls       int
}

func (r *systemOnePolicyAccountRepo) SetRateLimited(context.Context, int64, time.Time) error {
	r.rateLimitedCalls++
	return nil
}

func (r *systemOnePolicyAccountRepo) SetOverloaded(context.Context, int64, time.Time) error {
	r.overloadedCalls++
	return nil
}

func (r *systemOnePolicyAccountRepo) SetError(context.Context, int64, string) error {
	r.errorCalls++
	return nil
}

func (r *systemOnePolicyAccountRepo) GetByID(context.Context, int64) (*domain.Account, error) {
	return r.account, nil
}

func TestForwardSystemOnePricingAndMapping(t *testing.T) {
	for _, tc := range []struct {
		platform, public, outbound, billed string
		price                              float64
	}{
		{"typesafe", "jev-1.16.0", "internal", "jev-1.16.0", 0.042e-6},
		{"typesafe", "alias", "jev-preview", "jev-preview", 0.042e-6},
		{"ollama_cloud", "jev-latest", "clef-2", "clef-2", 0.24e-6},
		{"ollama_cloud", "clef:27b", "clef:27b", "clef:27b", 0.24e-6},
		{"typesafe", "local", "no-price", "local", 0.37e-6},
		{"typesafe", "unpriced", "unknown", "", 0},
		{"typesafe", "unknown-opus", "unknown", "", 0},
		{"typesafe", "factor", "unknown", "", 0},
	} {
		t.Run(tc.public, func(t *testing.T) {
			calls := 0
			svc := newSystemOneTestService(&systemOneHTTPUpstream{do: func(r *http.Request) (*http.Response, error) {
				calls++
				require.Equal(t, "http://fixture.test/v1/systemone", r.URL.String())
				require.Equal(t, "Bearer decision-test", r.Header.Get("Authorization"))
				raw, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.Contains(t, string(raw), `"model":"`+tc.outbound+`"`)
				require.Contains(t, string(raw), `"state":{"model":"original","n":9007199254740993}`)
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"model":"answered","answers":{},"usage":{"input_tokens":11,"output_tokens":2}}`))}, nil
			}})
			engine, ok := svc.billingService.(*appbilling.BillingService)
			require.True(t, ok)
			svc.resolver = appbilling.NewModelPricingResolver(nil, engine)
			rate := 0.37e-6
			group := &domain.Group{ID: 12, Platform: tc.platform, ModelPricing: []domain.ChannelModelPricing{{Models: []string{"local"}, InputPrice: &rate}, {Models: []string{"factor"}}}}
			group.CompileModelPricingIndex()
			account := &domain.Account{ID: 1, Platform: tc.platform, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "decision-test", "base_url": "http://fixture.test/v1/", "model_mapping": map[string]any{tc.public: tc.outbound}}}
			raw := `{"model":"` + tc.public + `","state":{"model":"original","n":9007199254740993},"questions":{"q":{"type":"noul"}}}`
			body := []byte(raw)
			model, err := typesafe.ValidateSystemOneRequest(body)
			require.NoError(t, err)
			res, err := svc.ForwardSystemOne(t.Context(), newSystemOneTestContext(), account, body, SystemOneRequest{Model: model, APIKey: &domain.APIKey{Group: group}})
			require.Equal(t, raw, string(body))
			if tc.billed == "" {
				var pricingErr *SystemOnePricingError
				require.ErrorAs(t, err, &pricingErr)
				require.Nil(t, res)
				require.Zero(t, calls)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 1, calls)
			require.Equal(t, tc.public, res.Model)
			require.Equal(t, tc.outbound, res.UpstreamModel)
			require.Equal(t, "answered", res.UpstreamResponseModel)
			require.Equal(t, tc.billed, res.Pricing.model)
			require.InDelta(t, tc.price, res.Pricing.resolved.BasePricing.InputPricePerToken, 1e-15)
		})
	}
}

func TestSystemOnePoolKeepsProtocolBoundaries(t *testing.T) {
	svc := new(GatewayService)
	pool := approuting.WithCompositeCandidatePlatforms(t.Context(), []string{domain.PlatformTypeSafe, domain.PlatformOllamaCloud})
	native := WithSystemOnePool(pool)
	for _, platform := range []string{domain.PlatformTypeSafe, domain.PlatformOllamaCloud} {
		acc := &domain.Account{Platform: platform, Type: domain.AccountTypeAPIKey}
		require.True(t, svc.isAccountAllowedForPlatform(native, acc, "", false))
		denied := approuting.WithCompositePoolDeniedPlatforms(native, []string{platform})
		require.False(t, svc.isAccountAllowedForPlatform(denied, acc, "", false))
	}
	acc := &domain.Account{Platform: domain.PlatformTypeSafe, Type: domain.AccountTypeAPIKey}
	require.False(t, svc.isAccountAllowedForPlatform(pool, acc, "", false))
	acc.Type = domain.AccountTypeOAuth
	require.False(t, svc.isAccountAllowedForPlatform(native, acc, "", false))
}
