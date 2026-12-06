//go:build unit

package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const wsLimitTestMiB = int64(1024 * 1024)

func openAIWSLimitHeader(value string) http.Header {
	headers := http.Header{}
	headers.Set(openaiws.OpenAIWSMaxMessageBytesHeader, value)
	return headers
}

// recordOpenAIWSLimitForTest stores a limit for accountID and removes it when
// the test finishes, keeping the shared registry clean.
func recordOpenAIWSLimitForTest(t *testing.T, accountID int64, limit int64) {
	t.Helper()
	openaiws.RecordOpenAIWSUpstreamMessageLimit(accountID, openAIWSLimitHeader(strconv.FormatInt(limit, 10)))
	t.Cleanup(func() { openaiws.RecordOpenAIWSUpstreamMessageLimit(accountID, nil) })
}

func newOpenAIWSBridgeTestService(threshold int64) *OpenAIGatewayService {
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
	cfg.Gateway.OpenAIWS.HTTPBridgeThresholdBytes = threshold
	return &OpenAIGatewayService{cfg: cfg}
}

func TestOpenAIWSHTTPBridgeThreshold(t *testing.T) {
	tests := []struct {
		name        string
		accountType string
		configured  int64
		upstream    int64
		want        int64
		wantSource  string
	}{
		{name: "nothing known", accountType: domain.AccountTypeAPIKey, want: openaiws.OpenAIWSHTTPBridgeThresholdBytesDefault, wantSource: openaiws.OpenAIWSBridgeThresholdSourceConfig},
		{name: "configured only", accountType: domain.AccountTypeAPIKey, configured: 20 * wsLimitTestMiB, want: 20 * wsLimitTestMiB, wantSource: openaiws.OpenAIWSBridgeThresholdSourceConfig},
		{name: "upstream above local default never raises it", accountType: domain.AccountTypeAPIKey, upstream: 128 * wsLimitTestMiB, want: openaiws.OpenAIWSHTTPBridgeThresholdBytesDefault, wantSource: openaiws.OpenAIWSBridgeThresholdSourceConfig},
		{name: "configured caps upstream", accountType: domain.AccountTypeAPIKey, configured: 20 * wsLimitTestMiB, upstream: 128 * wsLimitTestMiB, want: 20 * wsLimitTestMiB, wantSource: openaiws.OpenAIWSBridgeThresholdSourceConfig},
		{name: "upstream below configured", accountType: domain.AccountTypeAPIKey, configured: 20 * wsLimitTestMiB, upstream: 10 * wsLimitTestMiB, want: 9 * wsLimitTestMiB, wantSource: openaiws.OpenAIWSBridgeThresholdSourceUpstream},
		{name: "upstream below margin", accountType: domain.AccountTypeAPIKey, upstream: wsLimitTestMiB / 2, want: wsLimitTestMiB / 2, wantSource: openaiws.OpenAIWSBridgeThresholdSourceUpstream},
		{name: "oauth fixed budget", accountType: domain.AccountTypeOAuth, want: openaiws.OpenAIWSOAuthRequestBudgetBytes, wantSource: openaiws.OpenAIWSBridgeThresholdSourceConfig},
		{name: "oauth upstream below budget", accountType: domain.AccountTypeOAuth, upstream: 64 * wsLimitTestMiB, want: 63 * wsLimitTestMiB, wantSource: openaiws.OpenAIWSBridgeThresholdSourceUpstream},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := &domain.Account{ID: int64(910000 + i), Platform: domain.PlatformOpenAI, Type: tt.accountType}
			if tt.upstream > 0 {
				recordOpenAIWSLimitForTest(t, account.ID, tt.upstream)
			}
			got, source := newOpenAIWSBridgeTestService(tt.configured).openAIWSHTTPBridgeThreshold(account)
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.wantSource, source)
		})
	}

	got, source := (&OpenAIGatewayService{}).openAIWSHTTPBridgeThreshold(nil)
	require.Equal(t, openaiws.OpenAIWSHTTPBridgeThresholdBytesDefault, got)
	require.Equal(t, openaiws.OpenAIWSBridgeThresholdSourceConfig, source)
}

func openAIWSFullInputPayloadForTest(size int64) []byte {
	prefix := `{"type":"response.create","model":"gpt-5","input":"`
	suffix := `"}`
	return []byte(prefix + strings.Repeat("x", int(size)-len(prefix)-len(suffix)) + suffix)
}

func TestShouldBridgeOpenAIWSHTTPFollowsUpstreamLimit(t *testing.T) {
	svc := newOpenAIWSBridgeTestService(0)
	payload := openAIWSFullInputPayloadForTest(12 * wsLimitTestMiB)

	known := &domain.Account{ID: 920001, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	recordOpenAIWSLimitForTest(t, known.ID, 10*wsLimitTestMiB)
	require.True(t, svc.shouldBridgeOpenAIWSHTTP(known, payload, ""),
		"a first message above the announced upstream limit is bridged")
	require.False(t, svc.shouldBridgeOpenAIWSHTTP(known, openAIWSFullInputPayloadForTest(5*wsLimitTestMiB), ""),
		"a first message below the announced upstream limit stays on WebSocket")
	require.False(t, svc.shouldBridgeOpenAIWSHTTP(known, payload, "resp_prev"),
		"continuations stay on their WebSocket")

	unknown := &domain.Account{ID: 920002, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	require.False(t, svc.shouldBridgeOpenAIWSHTTP(unknown, payload, ""),
		"without an announced limit the local threshold applies")
}

func TestShouldBridgeOpenAIWSPassthroughFirstMessageFollowsUpstreamLimit(t *testing.T) {
	svc := newOpenAIWSBridgeTestService(0)
	payload := []byte(`{"type":"response.create","model":"gpt-5","input":"` + strings.Repeat("x", int(3*wsLimitTestMiB)) + `"}`)

	small := &domain.Account{ID: 930001, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	recordOpenAIWSLimitForTest(t, small.ID, 2*wsLimitTestMiB)
	require.True(t, svc.shouldBridgeOpenAIWSPassthroughFirstMessage(small, payload))

	large := &domain.Account{ID: 930002, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	recordOpenAIWSLimitForTest(t, large.ID, 8*wsLimitTestMiB)
	require.False(t, svc.shouldBridgeOpenAIWSPassthroughFirstMessage(large, payload))
}

// TestOpenAIWSPassthroughLargeFirstMessageFollowsUpstreamLimit sends a first
// message under a 64 MiB API-key budget through the WebSocket ingress and
// checks that it is bridged to HTTP only when the account's last handshake
// announced a smaller limit; a larger announcement never raises the budget.
func TestOpenAIWSPassthroughLargeFirstMessageFollowsUpstreamLimit(t *testing.T) {
	tests := []struct {
		name          string
		accountID     int64
		upstreamLimit int64
		wantBridge    bool
	}{
		{name: "announced limit keeps WebSocket", accountID: 950001, upstreamLimit: 128 * wsLimitTestMiB},
		{name: "smaller announced limit bridges to HTTP", accountID: 950002, upstreamLimit: 8 * wsLimitTestMiB, wantBridge: true},
		{name: "unknown limit keeps local budget", accountID: 950003},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			if tt.upstreamLimit > 0 {
				recordOpenAIWSLimitForTest(t, tt.accountID, tt.upstreamLimit)
			}
			t.Cleanup(func() { openaiws.RecordOpenAIWSUpstreamMessageLimit(tt.accountID, nil) })

			cfg := &config.Config{}
			cfg.Security.URLAllowlist.Enabled = false
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			cfg.Gateway.MaxLineSize = appbilling.DefaultMaxLineSize
			cfg.Gateway.OpenAIWS.Enabled = true
			cfg.Gateway.OpenAIWS.APIKeyEnabled = true
			cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
			cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
			cfg.Gateway.OpenAIWS.IngressModeDefault = domain.OpenAIWSIngressModeCtxPool
			cfg.Gateway.OpenAIWS.ClientReadLimitBytes = 64 * wsLimitTestMiB
			cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
			cfg.Gateway.OpenAIWS.APIKeyWSMaxRequestBytes = 64 * wsLimitTestMiB

			upstreamConn := &openAIWSCaptureConn{events: [][]byte{
				[]byte(`{"type":"response.completed","response":{"id":"resp_large_ws","model":"gpt-5","usage":{"input_tokens":1,"output_tokens":1}}}`),
			}}
			dialer := &openAIWSCaptureDialer{conn: upstreamConn}
			sseBody := strings.Join([]string{
				`data: {"type":"response.created","response":{"id":"resp_large_bridge","model":"gpt-5"}}`,
				"",
				`data: {"type":"response.completed","response":{"id":"resp_large_bridge","model":"gpt-5","usage":{"input_tokens":1,"output_tokens":1}}}`,
				"",
			}, "\n")
			httpUpstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sseBody)),
			}}
			svc := &OpenAIGatewayService{
				cfg:                       cfg,
				httpUpstream:              httpUpstream,
				cache:                     &stubGatewayCache{},
				openaiWSResolver:          openaiws.NewOpenAIWSProtocolResolver(cfg),
				toolCorrector:             NewCodexToolCorrector(),
				openaiWSPassthroughDialer: dialer,
			}
			account := &domain.Account{
				ID:          tt.accountID,
				Platform:    domain.PlatformOpenAI,
				Type:        domain.AccountTypeAPIKey,
				Status:      domain.StatusActive,
				Schedulable: true,
				Concurrency: 1,
				Credentials: map[string]any{"api_key": "sk-test"},
				Extra: map[string]any{
					"openai_apikey_responses_websockets_v2_mode": domain.OpenAIWSIngressModePassthrough,
				},
			}

			errCh := make(chan error, 1)
			wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := coderws.Accept(w, r, nil)
				if err != nil {
					errCh <- err
					return
				}
				defer func() { _ = conn.CloseNow() }()
				conn.SetReadLimit(openaiws.ResolveOpenAIWSClientReadLimitBytes(cfg))
				_, firstMessage, err := conn.Read(r.Context())
				if err != nil {
					errCh <- err
					return
				}
				rec := httptest.NewRecorder()
				ginCtx, _ := gin.CreateTestContext(rec)
				ginCtx.Request = r
				errCh <- svc.ProxyResponsesWebSocketFromClient(r.Context(), ginCtx, conn, account, "sk-test", firstMessage, nil)
			}))
			defer wsServer.Close()

			payload := []byte(`{"type":"response.create","model":"gpt-5","stream":true,"input":"` + strings.Repeat("x", int(16*wsLimitTestMiB)) + `"}`)
			require.Greater(t, int64(len(payload)), openaiws.OpenAIWSHTTPBridgeThresholdBytesDefault)

			clientConn, _, err := coderws.Dial(context.Background(), "ws"+strings.TrimPrefix(wsServer.URL, "http"), nil)
			require.NoError(t, err)
			defer func() { _ = clientConn.CloseNow() }()
			writeCtx, cancelWrite := context.WithTimeout(context.Background(), 20*time.Second)
			require.NoError(t, clientConn.Write(writeCtx, coderws.MessageText, payload))
			cancelWrite()

			wantResponseID := "resp_large_ws"
			if tt.wantBridge {
				wantResponseID = "resp_large_bridge"
			}
			for {
				readCtx, cancelRead := context.WithTimeout(context.Background(), 10*time.Second)
				_, event, readErr := clientConn.Read(readCtx)
				cancelRead()
				require.NoError(t, readErr)
				if gjson.GetBytes(event, "type").String() == "response.completed" {
					require.Equal(t, wantResponseID, gjson.GetBytes(event, "response.id").String())
					break
				}
			}
			require.NoError(t, clientConn.Close(coderws.StatusNormalClosure, "done"))

			select {
			case proxyErr := <-errCh:
				if proxyErr != nil {
					require.Contains(t, proxyErr.Error(), "StatusNormalClosure")
				}
			case <-time.After(10 * time.Second):
				t.Fatal("timed out waiting for websocket proxy to finish")
			}

			if tt.wantBridge {
				require.Zero(t, dialer.DialCount())
				require.NotNil(t, httpUpstream.LastReq)
			} else {
				require.Equal(t, 1, dialer.DialCount())
				require.Nil(t, httpUpstream.LastReq)
			}
		})
	}
}
