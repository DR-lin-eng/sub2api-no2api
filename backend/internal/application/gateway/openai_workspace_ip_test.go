//go:build unit

package gateway

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const workspaceIPDeniedFixture = `{"error":{"code":"workspace_ip_not_authorized","type":"authentication_error","message":"private-workspace-diagnostic"}}`
const workspaceIPFailedEvent = `{"type":"response.failed","response":{"id":"resp_ip","status":"failed","error":{"status_code":401,"code":"ip_not_authorized","message":"private-network","extra":"private-details"},"usage":{"input_tokens":17,"output_tokens":3}}}`
const workspaceIPErrorEvent = `{"type":"error","status":401,"error":{"type":"ip_not_authorized","message":"private-network","headers":{"Set-Cookie":"private-cookie"}}}`
const workspaceIPPartialEvent = `{"type":"response.output_text.delta","response_id":"resp_ip","delta":"partial"}`

func TestOpenAIOAuthWorkspaceIPStreamBoundary(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, partial := range []bool{false, true} {
			for _, event := range []string{workspaceIPErrorEvent, workspaceIPFailedEvent} {
				eventType := gjson.Get(event, "type").String()
				t.Run(fmt.Sprintf("passthrough=%t/partial=%t/%s", passthrough, partial, eventType), func(t *testing.T) {
					body := "data: " + event + "\n\n"
					if partial {
						body = "data: " + workspaceIPPartialEvent + "\n\n" + body
					}
					resp := workspaceRoutingResponse(200, body)
					resp.Header.Set("Content-Type", "text/event-stream")
					resp.Header.Set("Retry-After", "11")
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
					svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), toolCorrector: NewCodexToolCorrector()}
					account := workspaceRoutingTestAccount()
					var err error
					var usage *domain.OpenAIUsage
					if passthrough {
						var result *openaiStreamingResultPassthrough
						result, err = svc.handleStreamingResponsePassthrough(t.Context(), resp, c, account, time.Now(), "model", "model")
						if result != nil {
							usage = result.usage
						}
					} else {
						var result *openaiStreamingResult
						result, err = svc.handleStreamingResponse(t.Context(), resp, c, account, time.Now(), "model", "model")
						if result != nil {
							usage = result.usage
						}
					}
					var failure *domain.UpstreamFailoverError
					require.NotContains(t, rec.Body.String(), "private-")
					require.NotContains(t, fmt.Sprint(err), "private-")
					if !partial {
						require.ErrorAs(t, err, &failure)
						require.Equal(t, OpenAIWorkspaceIPDeniedReason, failure.Reason)
						require.Equal(t, 11*time.Second, failure.UpstreamRetryAfter)
						require.Empty(t, rec.Body.String())
						return
					}
					require.NotErrorAs(t, err, &failure)
					require.Contains(t, rec.Body.String(), "partial")
					require.Contains(t, rec.Body.String(), OpenAIWorkspaceIPDeniedMessage)
					if event == workspaceIPFailedEvent {
						require.NotNil(t, usage)
						require.Equal(t, 17, usage.InputTokens)
					}
				})
			}
		}
	}
}

func TestOpenAIOAuthWorkspaceIPPassthroughWebSocket(t *testing.T) {
	for _, partial := range []bool{false, true} {
		t.Run(fmt.Sprintf("partial=%t", partial), func(t *testing.T) {
			cfg := passthroughLifecycleConfig()
			cfg.Gateway.OpenAIWS.OAuthEnabled = true
			upstream := newStagedPassthroughConn()
			svc := newPassthroughLifecycleService(cfg, upstream)
			account := workspaceRoutingTestAccount()
			account.Concurrency = 1
			account.Extra = map[string]any{"openai_oauth_responses_websockets_v2_mode": domain.OpenAIWSIngressModePassthrough}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			completed := make(chan *domain.OpenAIForwardResult, 1)
			hooks := &openaiws.OpenAIWSIngressHooks{AfterTurn: func(_ int, result *domain.OpenAIForwardResult, _ error) {
				completed <- result
			}}
			server, serverErr := startPassthroughLifecycleServer(t, ctx, svc, account, hooks)
			defer server.Close()
			client := dialPassthroughLifecycleClient(t, server)
			defer func() { _ = client.CloseNow() }()
			if !partial {
				upstream.Send(workspaceIPErrorEvent)
				select {
				case err := <-serverErr:
					var failure *domain.UpstreamFailoverError
					require.ErrorAs(t, err, &failure)
					require.Equal(t, OpenAIWorkspaceIPDeniedReason, failure.Reason)
					require.False(t, failure.ShouldRetryNextAccount())
					require.NotContains(t, err.Error(), "private-")
				case <-ctx.Done():
					t.Fatal("denied websocket did not terminate")
				}
				return
			}
			upstream.Send(workspaceIPPartialEvent)
			_, output, err := client.Read(ctx)
			require.NoError(t, err)
			require.Contains(t, string(output), "partial")
			upstream.Send(workspaceIPFailedEvent)
			_, failure, err := client.Read(ctx)
			require.NoError(t, err)
			require.NotContains(t, string(failure), "private-")
			require.Equal(t, "resp_ip", gjson.GetBytes(failure, "response.id").Str)
			require.Equal(t, "permission_error", gjson.GetBytes(failure, "response.error.type").Str)
			select {
			case result := <-completed:
				require.NotNil(t, result)
				require.Equal(t, 17, result.Usage.InputTokens)
				require.Equal(t, 3, result.Usage.OutputTokens)
			case <-ctx.Done():
				t.Fatal("missing terminal usage")
			}
		})
	}
}

func TestOpenAIOAuthWorkspaceIPStopsRecovery(t *testing.T) {
	for _, stage := range []string{"discovery", "http", "passthrough", "handshake", "warmup", "event"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", stage, stream), func(t *testing.T) {
				events := []string{`{"type":"error","error":{"code":"validate_whitelist_failed","type":"authentication_error"}}`}
				if stage == "event" {
					events = append([]string{`{"type":"response.completed","response":{"id":"resp_warm"}}`}, events...)
				}
				svc, account, c, rec, conn := newCodexPrewarmNonStreamFixture(t, events...)
				account.Credentials["chatgpt_account_id"] = "workspace-71"
				account.Credentials["refresh_token"] = "fixture"
				account.Extra[domain.CodexPrewarmContinuationExtraKey] = stage == "handshake" || stage == "warmup" || stage == "event"
				account.Extra["openai_passthrough"] = stage == "passthrough"
				svc.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
				svc.openAITokenProvider = &dispatchTokenProvider{refresh: func() error {
					t.Error("network denial must not rotate credentials")
					return nil
				}}
				rejection := workspaceRoutingResponse(http.StatusUnauthorized, workspaceIPDeniedFixture)
				rejection.Header.Set("Retry-After", "13")
				rejection.Header.Set("Set-Cookie", "private-cookie")
				upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{rejection, workspaceRoutingCompletedResponse()}}
				svc.httpUpstream = upstream
				expectedHTTP, expectedWrites := 1, 0
				switch stage {
				case "discovery":
					svc.enableOpenAIWorkspaceRouting()
				case "handshake":
					expectedHTTP = 0
					svc.openaiWSPool.SetClientDialerForTest(&openAIWSRejectDialer{
						statusCode: http.StatusUnauthorized, responseBody: []byte(workspaceIPDeniedFixture), responseHeaders: rejection.Header,
					})
				case "warmup":
					expectedHTTP, expectedWrites = 0, 1
				case "event":
					expectedHTTP, expectedWrites = 0, 2
				}
				body := []byte(fmt.Sprintf(`{"model":"gpt-5.5","stream":%t,"input":"hello"}`, stream))
				result, err := svc.Forward(t.Context(), c, account, body)
				require.Nil(t, result)
				var failure *domain.UpstreamFailoverError
				require.ErrorAs(t, err, &failure)
				require.Equal(t, OpenAIWorkspaceIPDeniedReason, failure.Reason)
				require.Equal(t, 401, failure.StatusCode)
				require.Equal(t, 403, failure.ClientStatusCode)
				require.False(t, failure.RetryableOnSameAccount)
				require.False(t, failure.ShouldRetryNextAccount())
				require.False(t, failure.ShouldReportAccountScheduleFailure())
				require.NotContains(t, string(failure.ResponseBody), "private-")
				require.Empty(t, failure.ResponseHeaders.Get("Set-Cookie"))
				if expectedWrites == 0 {
					require.Equal(t, 13*time.Second, failure.UpstreamRetryAfter)
				}
				require.Empty(t, rec.Body.String())
				require.Len(t, upstream.Requests, expectedHTTP)
				require.Len(t, conn.writes, expectedWrites)
				_, attempted := c.Get(ops.OpsUpstreamErrorsKey)
				require.False(t, attempted)
				_, cached := svc.openAIWorkspaceRoutingCache.Load(account.ID)
				require.False(t, cached)
			})
		}
	}
}

func TestOpenAIOAuthWorkspaceIPRequiresStructuredEvidence(t *testing.T) {
	account := workspaceRoutingTestAccount()
	account.Credentials["refresh_token"] = "rt"
	for _, body := range []string{
		`{"error":{"code":"ip_not_authorized"}}`, `{"error":{"type":"ip_not_authorized"}}`,
		`{"error":{"code":"validate_whitelist_failed"}}`, workspaceIPDeniedFixture,
	} {
		require.False(t, shouldRefreshOpenAIOAuth401(account, http.StatusUnauthorized, []byte(body)))
		require.Nil(t, openAIWorkspaceIPFailure(account, http.StatusForbidden, nil, []byte(body)))
	}
	for _, body := range []string{`{"error":{"message":"ip_not_authorized"}}`, `{"detail":"Unauthorized"}`, `{"error":{"type":"workspace_ip_not_authorized"}}`, workspaceIPDeniedFixture + "invalid"} {
		require.True(t, shouldRefreshOpenAIOAuth401(account, http.StatusUnauthorized, []byte(body)))
	}
	account.Type = domain.AccountTypeAPIKey
	require.Nil(t, openAIWorkspaceIPFailure(account, 401, nil, []byte(workspaceIPDeniedFixture)))
	account.Type, account.Platform = domain.AccountTypeOAuth, domain.PlatformGrok
	require.Nil(t, openAIWorkspaceIPFailure(account, 401, nil, []byte(workspaceIPDeniedFixture)))
}
