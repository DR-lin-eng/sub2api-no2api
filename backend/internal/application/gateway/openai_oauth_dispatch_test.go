//go:build unit

package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type dispatchTokenProvider struct {
	GatewayOpenAITokenProvider
	lookup    func()
	lookupErr error
	refresh   func() error
}

func (p *dispatchTokenProvider) GetAccessToken(_ context.Context, a *domain.Account) (string, error) {
	if p.lookup != nil {
		p.lookup()
	}
	if p.lookupErr != nil {
		return "", p.lookupErr
	}
	return a.GetOpenAIAccessToken(), nil
}

func (p *dispatchTokenProvider) RefreshAfterUnauthorized(context.Context, *domain.Account) error {
	return p.refresh()
}

type dispatchUsageRecorder struct{ calls int }

func (r *dispatchUsageRecorder) NotifyAccountUsed(*domain.Account) { r.calls++ }

func TestOpenAIOAuthDispatchSharedDiscoveryCancellation(t *testing.T) {
	for _, cancelLeader := range []bool{true, false} {
		t.Run(fmt.Sprintf("cancel_leader=%t", cancelLeader), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				started, release := make(chan struct{}), make(chan struct{})
				upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
					workspaceRoutingResponse(401, `{"detail":"Unauthorized"}`),
					workspaceRoutingResponse(401, `{"detail":"Unauthorized"}`),
				}}
				upstream.OnDo = func() {
					upstream.OnDo = nil
					close(started)
					<-release
				}
				svc := &OpenAIGatewayService{httpUpstream: upstream}
				svc.enableOpenAIWorkspaceRouting()
				account := workspaceRoutingTestAccount()
				leader, cancelFirst := context.WithCancel(t.Context())
				defer cancelFirst()
				waiter, cancelSecond := context.WithCancel(t.Context())
				defer cancelSecond()
				resolve := func(ctx context.Context) <-chan error {
					done := make(chan error, 1)
					go func() {
						upstreamCtx, cleanup := detachOpenAIUpstreamContext(ctx, account)
						defer cleanup()
						route, err := svc.resolveOpenAIWorkspaceRouting(upstreamCtx, account, "stored-token")
						if err == nil && (route == nil || route.backendOrigin != "NO_CONSTRAINT") {
							err = errors.New("missing discovery result")
						}
						done <- err
					}()
					return done
				}
				first := resolve(leader)
				<-started
				second := resolve(waiter)
				synctest.Wait()
				if cancelLeader {
					cancelFirst()
				} else {
					cancelSecond()
				}
				close(release)
				firstErr, secondErr := <-first, <-second
				if cancelLeader {
					require.ErrorIs(t, firstErr, context.Canceled)
					require.NoError(t, secondErr)
				} else {
					require.NoError(t, firstErr)
					require.ErrorIs(t, secondErr, context.Canceled)
					require.Len(t, upstream.Requests, 1)
				}
				require.LessOrEqual(t, len(upstream.Requests), 2)
				_, cached := svc.openAIWorkspaceRoutingCache.Load(account.ID)
				require.True(t, cached)
			})
		})
	}
}

func TestOpenAIOAuthDispatchCancellation(t *testing.T) {
	for _, stage := range []string{"expired", "lookup", "before_send", "after_discovery"} {
		for _, passthrough := range []bool{false, true} {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/passthrough=%t/stream=%t", stage, passthrough, stream), func(t *testing.T) {
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					provider := &dispatchTokenProvider{}
					activity := &dispatchUsageRecorder{}
					upstream := &testutil.HttpUpstreamRecorder{Resp: workspaceRoutingCompletedResponse()}
					svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, openAITokenProvider: provider, usageSync: activity}
					account := workspaceRoutingTestAccount()
					account.Extra = map[string]any{"openai_passthrough": passthrough}
					c := newWorkspaceRoutingTestContext(t)
					wantErr := context.Canceled
					wantCalls := 0
					switch stage {
					case "expired":
						expired, stop := context.WithDeadline(ctx, time.Now().Add(-time.Minute))
						defer stop()
						ctx, wantErr = expired, context.DeadlineExceeded
						provider.lookup = func() { t.Error("expired request entered credential lookup") }
					case "lookup":
						provider.lookup = cancel
					case "before_send":
						ctx = withOpenAIRequestCurrentCheck(ctx, func(context.Context) error {
							cancel()
							return nil
						})
					case "after_discovery":
						svc.enableOpenAIWorkspaceRouting()
						wantCalls = 1
						upstream.OnDo = cancel
						upstream.Responses = []*http.Response{workspaceRoutingResponse(401, `{"detail":"Unauthorized"}`)}
					}
					c.Request = c.Request.WithContext(ctx)
					body := []byte(fmt.Sprintf(`{"model":"gpt-5.5","stream":%t,"input":"hello"}`, stream))
					result, err := svc.Forward(ctx, c, account, body)
					require.Nil(t, result)
					require.ErrorIs(t, err, wantErr)
					require.True(t, IsOpenAIDispatchStopped(err), "%v", err)
					require.Len(t, upstream.Requests, wantCalls)
					require.Zero(t, activity.calls)
					require.Nil(t, svc.openAIAccountRuntimeBlockedFailover(account))
					_, logged := c.Get(ops.OpsUpstreamErrorsKey)
					require.False(t, logged)
					_, timed := c.Get(domain.OpsUpstreamLatencyMsKey)
					require.False(t, timed)
				})
			}
		}
	}
}

func TestOpenAIOAuthDispatchKeepsAcceptedRequestAlive(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	account := workspaceRoutingTestAccount()
	upstream := &testutil.HttpUpstreamRecorder{Resp: workspaceRoutingCompletedResponse(), OnDo: cancel}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	c := newWorkspaceRoutingTestContext(t)
	result, err := svc.Forward(ctx, c, account, []byte(`{"model":"gpt-5.5","stream":false,"input":"hello"}`))
	require.NoError(t, err)
	require.Len(t, upstream.Requests, 1)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	require.NoError(t, upstream.LastReq.Context().Err())
	require.Equal(t, 4, result.Usage.InputTokens)
	require.Equal(t, 2, result.Usage.OutputTokens)
}

func TestOpenAIOAuthDispatchAfter401(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, stream := range []bool{false, true} {
			for _, cancelRefresh := range []bool{false, true} {
				t.Run(fmt.Sprintf("passthrough=%t/stream=%t/cancel=%t", passthrough, stream, cancelRefresh), func(t *testing.T) {
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					c := newWorkspaceRoutingTestContext(t)
					account := workspaceRoutingTestAccount()
					account.Credentials["refresh_token"] = "local-refresh-fixture"
					account.Extra = map[string]any{"openai_passthrough": passthrough}
					upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
						workspaceRoutingResponse(401, `{"error":{"code":"token_expired","message":"sensitive-diagnostic"}}`),
						workspaceRoutingCompletedResponse(),
					}}
					calls := 0
					provider := &dispatchTokenProvider{refresh: func() error {
						calls++
						events := openAICompatOpsEvents(t, c)
						require.Len(t, events, 1)
						require.Equal(t, "auth_retry", events[0].Kind)
						require.Equal(t, http.StatusUnauthorized, events[0].UpstreamStatusCode)
						require.Equal(t, passthrough, events[0].Passthrough)
						require.NotContains(t, fmt.Sprintf("%+v", events[0]), "sensitive-diagnostic")
						if cancelRefresh {
							cancel()
						}
						return nil
					}}
					svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, openAITokenProvider: provider}
					body := []byte(fmt.Sprintf(`{"model":"gpt-5.5","stream":%t,"input":"hello"}`, stream))
					result, err := svc.Forward(ctx, c, account, body)
					require.Equal(t, 1, calls)
					if cancelRefresh {
						require.ErrorIs(t, err, context.Canceled)
						require.Nil(t, result)
						require.Len(t, upstream.Requests, 1)
						return
					}
					require.NoError(t, err)
					require.Len(t, upstream.Requests, 2)
					require.Equal(t, 4, result.Usage.InputTokens)
				})
			}
		}
	}
}

func TestOpenAIOAuthDispatchWSFallbackShares401Budget(t *testing.T) {
	svc, account, c, _, _ := newCodexPrewarmNonStreamFixture(t)
	account.Credentials["refresh_token"] = "fixture"
	svc.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
	reject := &openAIWSRejectDialer{statusCode: http.StatusUnauthorized, responseBody: []byte(`{"error":{"code":"token_expired"}}`)}
	svc.openaiWSPool.SetClientDialerForTest(reject)
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		workspaceRoutingResponse(401, `{"error":{"code":"token_expired"}}`),
		workspaceRoutingCompletedResponse(),
	}}
	svc.httpUpstream = upstream
	calls := 0
	svc.openAITokenProvider = &dispatchTokenProvider{refresh: func() error {
		calls++
		return nil
	}}
	result, err := svc.Forward(t.Context(), c, account, []byte(`{"model":"gpt-5.5","stream":false,"input":"hello"}`))
	require.Nil(t, result)
	var failover *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failover)
	require.Equal(t, http.StatusUnauthorized, failover.StatusCode)
	require.Equal(t, 1, calls)
	require.EqualValues(t, 2, reject.dialCount.Load())
	require.Len(t, upstream.Requests, 1)
	events := openAICompatOpsEvents(t, c)
	require.NotEmpty(t, events)
	require.Equal(t, "ws_handshake", events[0].Stage)
}

func TestOpenAIOAuthDispatchWSLargeDialogueIsNotActivityLabelInference(t *testing.T) {
	svc, account, c, _, conn := newCodexPrewarmNonStreamFixture(t,
		`{"type":"response.completed","response":{"id":"resp_warm","output":[]}}`,
		`{"type":"response.completed","response":{"id":"resp_final","status":"completed","output":[],"usage":{"input_tokens":3,"output_tokens":2}}}`,
	)
	svc.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
	text := strings.Repeat("a", 189000)
	body := []byte(`{"model":"gpt-5.5","stream":false,"input":[{"role":"user","content":"` + text + `"}]}`)
	result, err := svc.Forward(t.Context(), c, account, body)
	require.NoError(t, err)
	require.True(t, result.OpenAIWSMode)
	require.Equal(t, "resp_final", result.RequestID)
	require.Equal(t, "resp_final", result.ResponseID)
	conn.mu.Lock()
	defer conn.mu.Unlock()
	require.Len(t, conn.writes, 2)
	require.Equal(t, "resp_warm", conn.writes[1]["previous_response_id"])
	input, ok := conn.writes[1]["input"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, input)
	user, ok := input[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "user", user["role"])
	require.Contains(t, fmt.Sprint(user["content"]), text)
}

func TestOpenAIOAuthDispatchExpiredIsDistinctFromTransportTimeout(t *testing.T) {
	require.False(t, IsOpenAIDispatchStopped(context.DeadlineExceeded))
	require.True(t, errors.Is(errOpenAIExpiredBeforeDispatch, context.DeadlineExceeded))
}

func TestOpenAIOAuthDispatchCountTokensIssuerFailure(t *testing.T) {
	for _, status := range []int{401, 429, 503} {
		for _, anthropic := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d/anthropic=%t", status, anthropic), func(t *testing.T) {
				c := newWorkspaceRoutingTestContext(t)
				account := workspaceRoutingTestAccount()
				upstream := &testutil.HttpUpstreamRecorder{}
				rejected := gatewayprotocol.OpenAIAuthenticatedError(502, "OPENAI_OAUTH_TOKEN_REFRESH_FAILED", "refresh failed",
					status, http.Header{"Retry-After": {"12"}}, []byte(workspaceIPDeniedFixture))
				svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, openAITokenProvider: &dispatchTokenProvider{lookupErr: rejected}}
				var err error
				if anthropic {
					err = svc.ForwardCountTokensAsAnthropic(t.Context(), c, account, []byte(`{"model":"claude-opus-4-1","messages":[{"role":"user","content":"hello"}]}`), "gpt-5.4")
				} else {
					err = svc.ForwardResponsesInputTokens(t.Context(), c, account, []byte(`{"model":"gpt-5.4","input":"hello"}`))
				}
				var failure *domain.UpstreamFailoverError
				require.ErrorAs(t, err, &failure)
				require.Equal(t, status, failure.StatusCode)
				require.Equal(t, 12*time.Second, failure.UpstreamRetryAfter)
				require.False(t, failure.ShouldRetryNextAccount())
				require.False(t, c.Writer.Written())
				require.Empty(t, upstream.Requests)
			})
		}
	}
}

func TestOpenAIOAuthDispatchTemporaryRefreshFailureIsNotRevocation(t *testing.T) {
	for _, status := range []int{401, 429, 503} {
		for _, passthrough := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d/passthrough=%t", status, passthrough), func(t *testing.T) {
				account := workspaceRoutingTestAccount()
				account.Credentials["refresh_token"] = "fixture"
				account.Extra = map[string]any{"openai_passthrough": passthrough}
				c := newWorkspaceRoutingTestContext(t)
				upstream := &testutil.HttpUpstreamRecorder{Resp: workspaceRoutingResponse(401, `{"detail":"Unauthorized"}`)}
				provider := &dispatchTokenProvider{refresh: func() error {
					body := []byte(`{"error":{"code":"temporarily_unavailable"}}`)
					if status == 401 {
						body = []byte(workspaceIPDeniedFixture)
					}
					return gatewayprotocol.OpenAIAuthenticatedError(502, "OPENAI_OAUTH_TOKEN_REFRESH_FAILED", "refresh failed", status, http.Header{"Retry-After": {"45"}}, body)
				}}
				svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, openAITokenProvider: provider}
				_, err := svc.Forward(t.Context(), c, account, []byte(`{"model":"gpt-5.5","input":"hello"}`))
				var failure *domain.UpstreamFailoverError
				require.ErrorAs(t, err, &failure)
				require.False(t, failure.ShouldRetryNextAccount())
				require.False(t, failure.ShouldReportAccountScheduleFailure())
				require.Equal(t, status, failure.StatusCode)
				require.Equal(t, 45*time.Second, failure.UpstreamRetryAfter)
				if status == 401 {
					require.Equal(t, OpenAIWorkspaceIPDeniedReason, failure.Reason)
				}
				require.Len(t, upstream.Requests, 1)
				require.Len(t, openAICompatOpsEvents(t, c), 1)
			})
		}
	}
}

func TestOpenAIOAuthDesktopDeviceCheckCancellation(t *testing.T) {
	for _, tc := range []struct {
		stage string
		want  error
	}{
		{"timeout", context.DeadlineExceeded}, {"canceled", context.Canceled}, {"registration", context.Canceled},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			provider := nativeProofFixture{err: fmt.Errorf("private detail: %w", tc.want)}
			upstream := &testutil.HttpUpstreamRecorder{Resp: workspaceRoutingResponse(200, "{}")}
			wantRequests := 0
			if tc.stage == "registration" {
				provider.err = nil
				upstream.OnDo = cancel
				upstream.Resp.Header.Set("Set-Cookie", "_devicecheck=fixture; Path=/; Secure; Max-Age=300")
				wantRequests = 1
			}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, liveAttestation: provider}
			svc.cfg.Gateway.OpenAIDesktopDeviceCheckEnabled = true
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://chatgpt.com/backend-api/messaging/rooms/room/messages", nil)
			require.NoError(t, err)
			_, err = svc.doAccountHTTPUpstream(req, "", workspaceRoutingTestAccount())
			require.ErrorIs(t, err, tc.want)
			require.NotContains(t, err.Error(), "private detail")
			require.Len(t, upstream.Requests, wantRequests)
			require.Empty(t, svc.openAIDeviceCookies)
		})
	}
}

func TestOpenAIOAuthDispatchImageCancelAfterPrepare(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	svc, upstream := newChatGPTAppImageTestServiceWithPrepare(t, func(w http.ResponseWriter, r *http.Request) {
		cancel()
		_, _ = fmt.Fprint(w, `{"token":"fixture-requirements-token"}`)
	}, func(http.ResponseWriter, *http.Request) { t.Error("canceled image request reached generation") })
	body := []byte(`{"model":"gpt-image-2","prompt":"local fixture"}`)
	c := newOpenAIImagesContext(t, body)
	parsed, err := svc.ParseOpenAIImagesRequest(c, body)
	require.NoError(t, err)
	result, err := svc.ForwardImages(ctx, c, chatGPTAppImageTestAccount(), body, parsed, "")
	require.Nil(t, result)
	require.ErrorIs(t, err, context.Canceled)
	require.True(t, IsOpenAIDispatchStopped(err))
	require.Empty(t, upstream.imageCalls())
}
