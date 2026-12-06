//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func openAICapacityShedModelRuleAccount(accountType string) *domain.Account {
	return &domain.Account{
		ID: 101, Platform: domain.PlatformOpenAI, Type: accountType, Status: domain.StatusActive, Schedulable: true,
		Credentials: map[string]any{
			"temp_unschedulable_enabled": true,
			"temp_unschedulable_rules": []any{map[string]any{
				"error_code": http.StatusServiceUnavailable, "keywords": []any{"overloaded"},
				"duration_minutes": 5, "scope": domain.TempUnschedScopeModel,
			}},
			"model_mapping": map[string]any{"alias": "gpt-6.1-sol", "gpt-6.1-sol": "must-not-remap"},
		},
	}
}

func TestOpenAICapacityShedModelRule_StreamReaders(t *testing.T) {

	readers := []struct {
		name string
		run  func(*OpenAIGatewayService, *gin.Context, *http.Response, *domain.Account, []byte) error
	}{
		{"stream", func(s *OpenAIGatewayService, c *gin.Context, r *http.Response, a *domain.Account, _ []byte) error {
			_, err := s.handleStreamingResponse(c.Request.Context(), r, c, a, time.Now(), "alias", "gpt-6.1-sol")
			return err
		}},
		{"passthrough", func(s *OpenAIGatewayService, c *gin.Context, r *http.Response, a *domain.Account, _ []byte) error {
			_, err := s.handleStreamingResponsePassthrough(c.Request.Context(), r, c, a, time.Now(), "alias", "gpt-6.1-sol")
			return err
		}},
		{"buffered", func(s *OpenAIGatewayService, c *gin.Context, r *http.Response, a *domain.Account, body []byte) error {
			_, err := s.handleSSEToJSONWithAccount(r, c, body, "alias", "gpt-6.1-sol", a, false)
			return err
		}},
		{"buffered_passthrough", func(s *OpenAIGatewayService, c *gin.Context, r *http.Response, a *domain.Account, body []byte) error {
			_, err := s.handlePassthroughSSEToJSONWithAccount(r, c, body, "alias", "gpt-6.1-sol", a)
			return err
		}},
	}
	for _, accountType := range []string{domain.AccountTypeOAuth, domain.AccountTypeSetupToken, domain.AccountTypeAPIKey} {
		for _, reader := range readers {
			for _, frame := range []struct{ name, payload string }{
				{"error", `{"type":"error","error":{"code":"server_is_overloaded","type":"service_unavailable_error","message":"Our servers are currently overloaded. Please try again later."}}`},
				{"response.failed", `{"type":"response.failed","response":{"error":{"code":"slow_down","message":"overloaded"}}}`},
			} {
				t.Run(accountType+"/"+reader.name+"/"+frame.name, func(t *testing.T) {
					repo := &testutil.ModelNotFoundAccountRepoStub{}
					svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, nil, nil, nil))}
					account := openAICapacityShedModelRuleAccount(accountType)
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
					body := "data: " + frame.payload + "\n\n"
					resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
						Body: io.NopCloser(strings.NewReader(body))}

					err := reader.run(svc, c, resp, account, []byte(body))

					var failover *domain.UpstreamFailoverError
					require.ErrorAs(t, err, &failover)
					require.Len(t, repo.ModelRateLimitCalls, 1)
					require.False(t, failover.RetryableOnSameAccount, "a matching model cooldown must stop same-account replay")
					require.True(t, failover.Scope == domain.GatewayFailureScopeRequest, "do not enable generic account-wide cooldowns")
					call := repo.ModelRateLimitCalls[0]
					require.Equal(t, "gpt-6.1-sol", call.Scope, "use the already mapped scheduling model")
					require.WithinDuration(t, time.Now().Add(5*time.Minute), call.ResetAt, time.Second)
					var state domain.TempUnschedState
					require.NoError(t, json.Unmarshal([]byte(call.Reason), &state))
					require.Equal(t, domain.TempUnschedScopeModel, state.Scope)
					require.Equal(t, http.StatusServiceUnavailable, state.StatusCode)
					require.Zero(t, repo.TempCalls)
					require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
					require.False(t, c.Writer.Written())
					require.Empty(t, rec.Body.String())
				})
			}
		}
	}
}

func TestOpenAICapacityModelRuleHTTPAndOutputIsolation(t *testing.T) {
	for _, keyword := range []string{"overloaded", "output-only"} {
		repo := &testutil.ModelNotFoundAccountRepoStub{}
		svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, nil, nil, nil))}
		account := openAICapacityShedModelRuleAccount(domain.AccountTypeOAuth)
		rules := account.Credentials["temp_unschedulable_rules"].([]any)
		rules[0].(map[string]any)["keywords"] = []any{keyword}
		body := []byte(`{"error":{"code":"server_is_overloaded","message":"overloaded"},"output":[{"text":"output-only"}]}`)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		failure := svc.failoverOpenAIUpstreamHTTPError(context.Background(), c, account, &http.Response{StatusCode: 503, Header: http.Header{}}, body, "overloaded", "gpt-6.1-sol")
		require.NotNil(t, failure)
		if keyword == "overloaded" {
			require.Len(t, repo.ModelRateLimitCalls, 1)
			require.False(t, failure.RetryableOnSameAccount)
		} else {
			require.Empty(t, repo.ModelRateLimitCalls)
			require.True(t, failure.RetryableOnSameAccount)
		}
		require.Zero(t, repo.TempCalls)
	}
}

func TestOpenAICapacityModelRulePreservesDefaultScopeAndWriteFailureIsolation(t *testing.T) {
	for _, name := range []string{"default_scope", "account_scope", "grok", "disabled", "missing_model", "write_failed"} {
		t.Run(name, func(t *testing.T) {
			repo := &testutil.ModelNotFoundAccountRepoStub{}
			svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, nil, nil, nil))}
			account := openAICapacityShedModelRuleAccount(domain.AccountTypeOAuth)
			rule := account.Credentials["temp_unschedulable_rules"].([]any)[0].(map[string]any)
			model := "gpt-6.1-sol"
			switch name {
			case "default_scope":
				delete(rule, "scope")
			case "account_scope":
				rule["scope"] = domain.TempUnschedScopeAccount
			case "grok":
				account.Platform = domain.PlatformGrok
			case "disabled":
				account.Credentials["temp_unschedulable_enabled"] = false
			case "missing_model":
				model = ""
			case "write_failed":
				repo.ModelRateLimitErr = errors.New("fixture write failed")
			}
			payload := []byte(`{"error":{"code":"server_is_overloaded","message":"overloaded"}}`)
			matched := svc.applyOpenAICapacityModelCooldown(context.Background(), account, 503, payload, model)
			require.Equal(t, name == "write_failed", matched, "the existing rule owner fails over this attempt even when model persistence fails")
			require.Zero(t, repo.TempCalls)
			require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
			if name != "write_failed" {
				require.Empty(t, repo.ModelRateLimitCalls)
			}
		})
	}
}

func TestOpenAICapacityModelRuleJSONAfterOutputCoolsModelWithoutReplay(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, nil, nil, nil))}
	account := openAICapacityShedModelRuleAccount(domain.AccountTypeOAuth)
	for _, output := range []string{`[]`, `[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"already produced"}]}]`} {
		repo.ModelRateLimitCalls = nil
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		body := []byte(`{"status":"failed","error":{"code":"server_is_overloaded","message":"overloaded"},"output":` + output + `}`)
		resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(body)))}
		_, err := svc.handleNonStreamingResponse(context.Background(), resp, c, account, "alias", "gpt-6.1-sol")
		require.Error(t, err)
		require.Len(t, repo.ModelRateLimitCalls, 1)
		require.Equal(t, "gpt-6.1-sol", repo.ModelRateLimitCalls[0].Scope)
		var failover *domain.UpstreamFailoverError
		if output == `[]` {
			require.ErrorAs(t, err, &failover)
			require.False(t, failover.RetryableOnSameAccount)
		} else {
			require.False(t, errors.As(err, &failover), "output must never be replayed")
			require.Equal(t, http.StatusBadGateway, rec.Code)
		}
	}
}
