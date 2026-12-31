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

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNewOpenAIWSDialAuthFailoverSanitizesTransportDetails(t *testing.T) {
	svc := &OpenAIGatewayService{}
	account := &domain.Account{ID: 801, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	wsErr := openaiws.WrapOpenAIWSFallback("auth_failed", &openaiws.OpenAIWSDialError{
		StatusCode:      http.StatusUnauthorized,
		ResponseHeaders: http.Header{"X-Request-Id": []string{"rid-ws-401"}},
		ResponseBody:    []byte(`{"error":{"message":"token expired"}}`),
		Err:             errors.New("failed to WebSocket dial: expected handshake response status code 101 but got 401"),
	})

	failoverErr := svc.newOpenAIWSDialAuthFailover(context.Background(), account, "gpt-5.6-luna", wsErr)
	require.NotNil(t, failoverErr)
	require.Equal(t, http.StatusUnauthorized, failoverErr.StatusCode)
	require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
	require.True(t, failoverErr.ShouldRetryNextAccount())
	require.Equal(t, "rid-ws-401", failoverErr.ResponseHeaders.Get("X-Request-Id"))
	require.Contains(t, string(failoverErr.ResponseBody), openaiws.OpenAIWSAuthenticationFailureClientMessage)
	require.NotContains(t, string(failoverErr.ResponseBody), "expected handshake response")
	require.NotContains(t, string(failoverErr.ResponseBody), "token expired")

	statusFromMessage := svc.newOpenAIWSDialAuthFailover(
		context.Background(),
		account,
		"gpt-5.6-luna",
		&openaiws.OpenAIWSDialError{Err: errors.New("failed to WebSocket dial: expected handshake response status code 101 but got 401")},
	)
	require.NotNil(t, statusFromMessage)
	require.Equal(t, http.StatusUnauthorized, statusFromMessage.StatusCode)
}

func TestForwardWSDial401SilentlyFallsBackToHTTP(t *testing.T) {

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request.Header.Set("User-Agent", "codex_cli_rs/0.146.0")

	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = false
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	cfg.Gateway.OpenAIWS.Enabled = true
	cfg.Gateway.OpenAIWS.OAuthEnabled = true
	cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
	rejectDialer := &openAIWSRejectDialer{
		statusCode:      http.StatusUnauthorized,
		responseHeaders: http.Header{"X-Request-Id": []string{"rid-forward-ws-401"}},
		responseBody:    []byte(`{"error":{"message":"expired bearer token"}}`),
		err:             errors.New("failed to WebSocket dial: expected handshake response status code 101 but got 401"),
	}
	pool := openaiws.NewOpenAIWSConnPool(cfg)
	pool.SetClientDialerForTest(rejectDialer)
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			`data: {"type":"response.output_text.delta","response_id":"resp_http_401","delta":"ok"}`,
			"",
			`data: {"type":"response.completed","response":{"id":"resp_http_401","model":"gpt-5.6-luna","usage":{"input_tokens":1,"output_tokens":1}}}`,
			"",
		}, "\n"))),
	}}
	svc := &OpenAIGatewayService{
		cfg:              cfg,
		httpUpstream:     upstream,
		openaiWSResolver: openaiws.NewOpenAIWSProtocolResolver(cfg),
		openaiWSPool:     pool,
		toolCorrector:    NewCodexToolCorrector(),
	}
	account := &domain.Account{
		ID: 802, Name: "oauth-ws-401", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Status: domain.StatusActive, Schedulable: true, Concurrency: 1,
		Credentials: map[string]any{"access_token": "expired", "chatgpt_account_id": "chatgpt-401"},
		Extra:       map[string]any{"responses_websockets_v2_enabled": true},
	}
	// A keepalive may commit HTTP 200 before the upstream WS handshake returns.
	// It is not semantic output and must not make the 401 visible to the client.
	keepaliveBytes, keepaliveErr := c.Writer.Write([]byte(":\n\n"))
	require.NoError(t, keepaliveErr)
	recordOpenAIStreamKeepaliveBytes(c, keepaliveBytes)
	require.True(t, c.Writer.Written())
	require.False(t, openAIStreamClientOutputStarted(c, false))

	result, err := svc.Forward(
		context.Background(), c, account,
		[]byte(`{"model":"gpt-5.6-luna","stream":true,"input":"hello"}`),
	)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.False(t, result.OpenAIWSMode)
	require.Equal(t, int32(1), rejectDialer.dialCount.Load())
	require.NotNil(t, upstream.LastReq)
	require.Contains(t, recorder.Body.String(), "response.completed")
	require.NotContains(t, recorder.Body.String(), "expected handshake response")
	require.NotContains(t, recorder.Body.String(), "upstream_error")
}

func TestIngressWSDial401SilentlyFallsBackToHTTPBridge(t *testing.T) {
	for _, mode := range []string{domain.OpenAIWSIngressModeCtxPool, domain.OpenAIWSIngressModePassthrough} {
		t.Run(mode, func(t *testing.T) {

			cfg := &config.Config{}
			cfg.Security.URLAllowlist.Enabled = false
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			cfg.Gateway.OpenAIWS.Enabled = true
			cfg.Gateway.OpenAIWS.OAuthEnabled = true
			cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
			cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
			cfg.Gateway.OpenAIWS.IngressModeDefault = domain.OpenAIWSIngressModeCtxPool
			cfg.Gateway.OpenAIWS.DialTimeoutSeconds = 3
			cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 3
			cfg.Gateway.OpenAIWS.WriteTimeoutSeconds = 3

			rejectDialer := &openAIWSRejectDialer{
				statusCode: http.StatusUnauthorized,
				err:        errors.New("failed to WebSocket dial: expected handshake response status code 101 but got 401"),
			}
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(
					"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_ingress_http_401\",\"model\":\"gpt-5.6-luna\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n",
				)),
			}}
			svc := &OpenAIGatewayService{
				cfg: cfg, httpUpstream: upstream, cache: &stubGatewayCache{},
				openaiWSResolver: openaiws.NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector(),
			}
			if mode == domain.OpenAIWSIngressModePassthrough {
				svc.openaiWSPassthroughDialer = rejectDialer
			} else {
				pool := openaiws.NewOpenAIWSConnPool(cfg)
				pool.SetClientDialerForTest(rejectDialer)
				t.Cleanup(pool.Close)
				svc.openaiWSPool = pool
			}
			account := &domain.Account{
				ID: 803, Name: "ingress-ws-401", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
				Status: domain.StatusActive, Schedulable: true, Concurrency: 1,
				Credentials: map[string]any{"access_token": "oauth", "chatgpt_account_id": "chatgpt-ingress-401"},
				Extra: map[string]any{
					"responses_websockets_v2_enabled":           true,
					"openai_oauth_responses_websockets_v2_mode": mode,
				},
			}

			serverErr := make(chan error, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, acceptErr := coderws.Accept(w, r, nil)
				if acceptErr != nil {
					serverErr <- acceptErr
					return
				}
				defer func() { _ = conn.CloseNow() }()
				_, firstMessage, readErr := conn.Read(r.Context())
				if readErr != nil {
					serverErr <- readErr
					return
				}
				ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
				ginCtx.Request = r.Clone(r.Context())
				serverErr <- svc.ProxyResponsesWebSocketFromClient(
					r.Context(), ginCtx, conn, account, "oauth", firstMessage, nil,
				)
			}))
			defer server.Close()

			client, _, dialErr := coderws.Dial(context.Background(), "ws"+strings.TrimPrefix(server.URL, "http"), nil)
			require.NoError(t, dialErr)
			defer func() { _ = client.CloseNow() }()
			require.NoError(t, client.Write(
				context.Background(), coderws.MessageText,
				[]byte(`{"type":"response.create","model":"gpt-5.6-luna","stream":true,"input":"hello"}`),
			))
			readCtx, cancelRead := context.WithTimeout(context.Background(), 3*time.Second)
			_, event, readErr := client.Read(readCtx)
			cancelRead()
			require.NoError(t, readErr)
			require.Equal(t, "response.completed", gjson.GetBytes(event, "type").String())
			require.NotContains(t, string(event), "upstream_error")
			require.NoError(t, client.Close(coderws.StatusNormalClosure, "done"))

			select {
			case err := <-serverErr:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("silent 401 HTTP bridge fallback did not finish")
			}
			require.Equal(t, int32(1), rejectDialer.dialCount.Load())
			require.NotNil(t, upstream.LastReq)
		})
	}
}

func TestIngressDialFailureMatrix(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, status := range []int{0, 400, 401, 403, 404, 405, 426, 429, 501, 502, 503, 522, 529} {
			for _, first := range []bool{true, false} {
				svc := &OpenAIGatewayService{cfg: &config.Config{}}
				c, _ := newOpenAIUpstreamErrorTestContext(t)
				account := &domain.Account{ID: 3, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
				dial := &openaiws.OpenAIWSDialError{StatusCode: status, ResponseBody: []byte(`{"error":{"message":"test"}}`), ResponseHeaders: http.Header{"Retry-After": {"120"}}, Err: errors.New("dial error")}
				mapped, _ := svc.handleOpenAIWSIngressDialFailure(t.Context(), c, account, "m", dial, first, passthrough)
				var fail *domain.UpstreamFailoverError
				require.Equal(t, first && status != 400, errors.As(mapped, &fail), "status=%d first=%v", status, first)
				if fail != nil && status != 0 {
					require.Equal(t, status, fail.StatusCode)
					require.Equal(t, "120", fail.ResponseHeaders.Get("Retry-After"))
					if status == 501 {
						require.False(t, fail.ShouldReportAccountScheduleFailure())
					}
					if status == 429 {
						require.Equal(t, dial.ResponseBody, fail.ResponseBody)
					}
				}
			}
		}
	}
}
func TestIngressDialCancellationAndLocalQueueNeverSwitch(t *testing.T) {
	svc := &OpenAIGatewayService{}
	account := &domain.Account{ID: 11, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	for _, err := range []error{context.DeadlineExceeded, context.Canceled, openaiws.ErrOpenAIWSConnQueueFull, openaiws.ErrOpenAIWSPreferredConnUnavailable, errors.New("prepare headers")} {
		c, _ := newOpenAIUpstreamErrorTestContext(t)
		mapped, _ := svc.handleOpenAIWSIngressDialFailure(t.Context(), c, account, "m", err, true, false)
		var fail *domain.UpstreamFailoverError
		require.False(t, errors.As(mapped, &fail))
		require.ErrorIs(t, mapped, err)
	}
}
