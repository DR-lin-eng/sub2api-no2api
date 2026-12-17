//go:build unit

package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStreamRuleStatusAndScope(t *testing.T) {
	for _, tc := range []struct {
		name, payload, scope string
		status               int
		matches              bool
	}{
		{"nested", `{"type":"response.failed","response":{"error":{"status_code":503,"message":"relay busy"}}}`, "", 503, true},
		{"mapped", `{"type":"response.failed","response":{"error":{"message":"relay busy"}}}`, "", 502, true},
		{"flat", `{"type":"error","status_code":503,"message":"relay busy","model":"gpt-5.4"}`, "", 503, true},
		{"explicit beats mapped", `{"type":"response.failed","response":{"error":{"status_code":503,"message":"relay busy"}}}`, "", 502, false},
		{"request forbidden", `{"type":"response.failed","response":{"error":{"status":403,"message":"relay busy"}}}`, domain.TempUnschedScopeAccount, 403, true},
		{"output only", `{"type":"response.failed","instructions":"relay busy","output":[{"text":"relay busy"}],"error":{"message":"unavailable"}}`, "", 502, false},
		{"workspace permission", `{"type":"response.failed","response":{"status":"failed","error":{"status":403,"message":"relay busy"}}}`, domain.TempUnschedScopeModel, 502, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &testutil.RateLimitAccountRepoStub{}
			svc := &OpenAIGatewayService{rateLimitService: scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)}
			account := openAICapacityShedModelRuleAccount(domain.AccountTypeAPIKey)
			account.Credentials["temp_unschedulable_rules"] = []any{map[string]any{"error_code": tc.status, "keywords": []any{"relay busy"}, "duration_minutes": 5, "scope": tc.scope}}
			model := "gpt-5.4"
			if tc.name == "flat" {
				model = ""
			}
			require.Equal(t, tc.matches, svc.applyCompatStreamTerminalAccountError(nil, account, []byte(tc.payload), model))
			if tc.matches && tc.scope != domain.TempUnschedScopeAccount {
				require.Equal(t, "gpt-5.4", repo.LastModelRateScope)
				require.Zero(t, repo.TempCalls)
			} else if tc.matches {
				require.Equal(t, 1, repo.TempCalls)
			} else {
				require.Zero(t, repo.TempCalls+repo.ModelRateLimitCalls)
			}
		})
	}
}

func TestStreamRuleReaders(t *testing.T) {
	const delta = "data: " + `{"type":"response.output_text.delta","delta":"partial"}` + "\n\n"
	const nested = "data: " + `{"type":"response.failed","response":{"status":"failed","error":{"status_code":503,"message":"relay busy"}}}` + "\n\n"
	const flat = "data: " + `{"type":"error","status_code":503,"message":"relay busy"}` + "\n\n"
	for _, mode := range []string{"stream", "passthrough", "buffered", "buffered-passthrough"} {
		for _, tc := range []struct{ name, body string }{{"before", nested}, {"after", delta + nested}, {"bare", flat}, {"duplicate", delta + flat + nested}} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				repo := &testutil.RateLimitAccountRepoStub{}
				svc := &OpenAIGatewayService{rateLimitService: scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)}
				account := openAICapacityShedModelRuleAccount(domain.AccountTypeAPIKey)
				account.Credentials["temp_unschedulable_rules"] = []any{map[string]any{"error_code": 503, "keywords": []any{"relay busy"}, "duration_minutes": 5}}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				r := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(tc.body))}
				var err error
				switch mode {
				case "stream":
					_, err = svc.handleStreamingResponse(c.Request.Context(), r, c, account, time.Now(), "alias", "gpt-6.1-sol")
				case "passthrough":
					_, err = svc.handleStreamingResponsePassthrough(c.Request.Context(), r, c, account, time.Now(), "alias", "gpt-6.1-sol")
				case "buffered":
					_, err = svc.handleSSEToJSONWithAccount(r, c, []byte(tc.body), "alias", "gpt-6.1-sol", account, false)
				default:
					_, err = svc.handlePassthroughSSEToJSONWithAccount(r, c, []byte(tc.body), "alias", "gpt-6.1-sol", account)
				}
				var failover *domain.UpstreamFailoverError
				if tc.name == "before" {
					require.ErrorAs(t, err, &failover)
					require.False(t, c.Writer.Written())
				}
				if tc.name == "after" {
					require.NotErrorAs(t, err, &failover)
				}
				require.Equal(t, 1, repo.ModelRateLimitCalls)
				require.Equal(t, "gpt-6.1-sol", repo.LastModelRateScope)
				require.Zero(t, repo.TempCalls)
			})
		}
	}
}

func TestStreamRuleBuiltInStatus(t *testing.T) {
	for _, tc := range []struct {
		name, raw           string
		rate, disable, temp int
	}{
		{"bad key", `{"status_code":401,"code":"invalid_api_key","message":"Incorrect API key"}`, 0, 1, 0},
		{"credential", `{"status":401,"code":"token_revoked","message":"relay busy"}`, 0, 1, 0},
		{"request scoped", `{"status_code":403,"type":"permission_error","message":"region not supported"}`, 0, 0, 0},
		{"429", `{"status_code":429,"type":"rate_limit_error","message":"rate limit reached"}`, 1, 0, 0},
		{"429 configured", `{"status_code":429,"type":"rate_limit_error","message":"rate limit reached"}`, 0, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &testutil.RateLimitAccountRepoStub{}
			svc := &OpenAIGatewayService{rateLimitService: scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)}
			account := &domain.Account{ID: 7, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
			if tc.name == "credential" {
				account.Credentials = map[string]any{"temp_unschedulable_enabled": true, "temp_unschedulable_rules": []any{map[string]any{"error_code": 401, "scope": "model", "keywords": []any{"relay busy"}, "duration_minutes": 10}}}
			}
			if tc.temp > 0 {
				account.Credentials = map[string]any{"temp_unschedulable_enabled": true, "temp_unschedulable_rules": []any{map[string]any{"error_code": 429, "scope": "account", "keywords": []any{"rate limit"}, "duration_minutes": 10}}}
			}
			payload := []byte(`{"type":"response.failed","response":{"status":"failed","error":` + tc.raw + `}}`)
			var rules openAIStreamRuleState
			_, _ = svc.handleOpenAIResponseFailedBeforeOutput(nil, account, false, "rid", payload, "", nil, "gpt-5.4", &rules)
			rules.apply(svc, nil, account, payload, "gpt-5.4")
			require.Equal(t, tc.rate, repo.RateLimitedCalls)
			require.Equal(t, tc.disable, repo.SetErrorCalls)
			require.Equal(t, tc.temp, repo.TempCalls)
			require.Zero(t, repo.ModelRateLimitCalls)
		})
	}
}

func TestStreamRuleCompatibilityBridges(t *testing.T) {
	const frames = "data: " + `{"type":"response.failed","response":{"status":"failed","error":{"status_code":503,"message":"relay busy"}}}` + "\n\n"
	for _, mode := range []string{"messages", "chat", "buffered messages", "buffered chat"} {
		t.Run(mode, func(t *testing.T) {
			repo := &testutil.RateLimitAccountRepoStub{}
			svc := &OpenAIGatewayService{rateLimitService: scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)}
			account := openAICapacityShedModelRuleAccount(domain.AccountTypeAPIKey)
			account.Credentials["temp_unschedulable_rules"] = []any{map[string]any{"error_code": 503, "keywords": []any{"relay busy"}, "duration_minutes": 5}}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(frames))}
			var err error
			switch mode {
			case "chat":
				_, err = svc.HandleChatStreamingResponse(resp, c, account, "alias", "alias", "gpt-6.1-sol", time.Now(), 0)
			case "messages":
				_, err = svc.handleAnthropicStreamingResponse(resp, c, account, "alias", "alias", "gpt-6.1-sol", time.Now(), 0)
			case "buffered messages":
				_, err = svc.handleAnthropicBufferedStreamingResponse(resp, c, account, "alias", "alias", "gpt-6.1-sol", time.Now())
			case "buffered chat":
				_, err = svc.handleChatBufferedStreamingResponse(resp, c, account, "alias", "alias", "gpt-6.1-sol", time.Now())
			}
			require.Error(t, err)
			require.Equal(t, 1, repo.ModelRateLimitCalls)
			require.Equal(t, "gpt-6.1-sol", repo.LastModelRateScope)
		})
	}
}
