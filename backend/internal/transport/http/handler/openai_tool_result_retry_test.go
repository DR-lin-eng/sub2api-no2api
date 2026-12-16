package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	toolRetryStart     = `{"type":"response.create","model":"gpt-5.1","store":false,"input":[{"type":"message","role":"user","content":"read fixture"}]}`
	toolRetryCall      = `{"id":"fc_fixture","type":"function_call","name":"read","arguments":"{}","call_id":"call_fixture"}`
	toolRetryResult    = `{"type":"function_call_output","call_id":"call_fixture","output":"already read once"}`
	toolRetryNext      = `{"type":"response.create","model":"gpt-5.1","store":false,"previous_response_id":"resp_parent","input":[` + toolRetryResult + `]}`
	toolRetryParent    = `{"type":"response.completed","response":{"id":"resp_parent","status":"completed","output":[{"type":"message","id":"msg_fixture","role":"assistant","content":[{"type":"output_text","text":"looking now"}]},` + toolRetryCall + `],"usage":{"input_tokens":7,"output_tokens":2}}}`
	toolRetryPreamble  = `{"type":"response.created","response":{"id":"resp_rejected","status":"in_progress"}}`
	toolRetryError     = `{"type":"upstream_error","code":"server_error","message":"Upstream service temporarily unavailable. Please retry your request."}`
	toolRetryFailure   = `{"type":"response.failed","response":{"id":"resp_rejected","status":"failed","error":` + toolRetryError + `}}`
	toolRetryCompleted = `{"type":"response.completed","response":{"id":"resp_retry","status":"completed","output":[],"usage":{"input_tokens":11,"output_tokens":3}}}`
	toolRetryFollowUp  = `{"type":"response.create","model":"gpt-5.1","store":false,"previous_response_id":"resp_retry","input":[{"type":"message","role":"user","content":"follow up"}]}`
	toolRetryLast      = `{"type":"response.completed","response":{"id":"resp_follow_up","status":"completed","output":[],"usage":{"input_tokens":13,"output_tokens":1}}}`
)

// The rejected attempt must never leak its preamble, repeat the tool
// request, or leave a stale reader consuming the next client turn.
func TestOpenAIWebSocketToolResultRetry(t *testing.T) {
	for _, mode := range []string{service.OpenAIWSIngressModeCtxPool, service.OpenAIWSIngressModePassthrough, service.OpenAIWSIngressModeHTTPBridge} {
		t.Run(mode, func(t *testing.T) {
			runToolResultRetry(t, mode, "gpt-5.1", toolRetryFailure, "")
		})
	}
}

func TestOpenAIWebSocketToolResultOverload(t *testing.T) {
	for _, mode := range []string{service.OpenAIWSIngressModeCtxPool, service.OpenAIWSIngressModePassthrough, service.OpenAIWSIngressModeHTTPBridge} {
		t.Run(mode, func(t *testing.T) {
			runToolResultRetry(t, mode, "gpt-5.2", `{"type":"error","error":{"code":"server_is_overloaded","message":"Our servers are currently overloaded. Please try again later."}}`, "")
		})
	}
}

func TestOpenAIWebSocketToolResultAfterOutputStops(t *testing.T) {
	for _, mode := range []string{service.OpenAIWSIngressModeCtxPool, service.OpenAIWSIngressModePassthrough, service.OpenAIWSIngressModeHTTPBridge} {
		t.Run(mode+"/text", func(t *testing.T) {
			runToolResultRetry(t, mode, "gpt-5.1", toolRetryFailure, `{"type":"response.output_text.delta","delta":"partial"}`)
		})
		t.Run(mode+"/tool", func(t *testing.T) {
			runToolResultRetry(t, mode, "gpt-5.1", toolRetryFailure, `{"type":"response.output_item.done","item":{"type":"function_call","call_id":"another","name":"read","arguments":"{}"}}`)
		})
	}
}

type toolRetryUpstream struct {
	service.HTTPUpstream
	mu       sync.Mutex
	requests []string
	failure  string
	partial  string
}

func (u *toolRetryUpstream) respond(body []byte) []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.requests = append(u.requests, string(body))
	switch len(u.requests) {
	case 1:
		return []string{`{"type":"response.output_item.done","output_index":1,"item":` + toolRetryCall + `}`, toolRetryParent}
	case 2:
		events := []string{toolRetryPreamble}
		if u.partial != "" {
			events = append(events, u.partial)
		}
		return append(events, u.failure)
	case 3:
		return []string{toolRetryCompleted}
	default:
		return []string{toolRetryLast}
	}
}

func (u *toolRetryUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	stream := "data: " + strings.Join(u.respond(body), "\n\ndata: ") + "\n\n"
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}, nil
}

func (u *toolRetryUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := coderws.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	for {
		_, body, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		for _, ev := range u.respond(body) {
			if err := conn.Write(r.Context(), coderws.MessageText, []byte(ev)); err != nil {
				return
			}
		}
	}
}

func runToolResultRetry(t *testing.T, mode, nextModel, failure, partial string) {
	t.Helper()
	u := &toolRetryUpstream{failure: failure, partial: partial}
	provider := httptest.NewServer(u)
	defer provider.Close()
	account := service.Account{
		ID: 9911, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 2,
		Credentials: map[string]any{"api_key": "fixture", "base_url": provider.URL},
		Extra:       map[string]any{"openai_apikey_responses_websockets_v2_enabled": true, "openai_apikey_responses_websockets_v2_mode": mode},
	}
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.Default.RateMultiplier = 1
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	cfg.Gateway.OpenAIWS = config.GatewayOpenAIWSConfig{
		Enabled: true, APIKeyEnabled: true, ResponsesWebsocketsV2: true, ModeRouterV2Enabled: true,
		DialTimeoutSeconds: 3, ReadTimeoutSeconds: 3, WriteTimeoutSeconds: 3, MaxConnsPerAccount: 2,
	}
	accountRepo := &openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{account}}
	usage := &openAIWSUsageHandlerUsageLogRepoStub{created: make(chan *service.UsageLog, 8)}
	billing := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	svc := service.NewOpenAIGatewayService(accountRepo, usage, nil, nil, nil, nil, nil, cfg, nil, nil, service.NewBillingService(cfg, nil), nil, billing, u, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
	cache := &concurrencyCacheMock{
		acquireUserSlotFn:    func(context.Context, int64, int, string) (bool, error) { return true, nil },
		acquireAccountSlotFn: func(context.Context, int64, int, string) (bool, error) { return true, nil },
	}
	h := &OpenAIGatewayHandler{gatewayService: svc, billingCacheService: billing, apiKeyService: &service.APIKeyService{},
		concurrencyHelper: NewConcurrencyHelper(service.NewConcurrencyService(cache), SSEPingFormatNone, time.Second), maxAccountSwitches: 2, cfg: cfg}
	groupID := int64(12)
	key := &service.APIKey{ID: 23, GroupID: &groupID, User: &service.User{ID: 34, Status: service.StatusActive}, Group: &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive}}
	router := gin.New()
	router.GET("/v1/responses", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), key)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.User.ID, Concurrency: 1})
		h.ResponsesWebSocket(c)
	})
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	conn, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/v1/responses", nil)
	require.NoError(t, err)
	defer func() { _ = conn.CloseNow() }()
	write := func(msg string) { t.Helper(); require.NoError(t, conn.Write(ctx, coderws.MessageText, []byte(msg))) }
	read := func() gjson.Result {
		t.Helper()
		_, data, err := conn.Read(ctx)
		require.NoError(t, err)
		return gjson.ParseBytes(data)
	}
	write(toolRetryStart)
	require.Equal(t, "call_fixture", read().Get("item.call_id").Str)
	require.Equal(t, "resp_parent", read().Get("response.id").Str)
	write(strings.Replace(toolRetryNext, "gpt-5.1", nextModel, 1))
	if partial != "" {
		require.Equal(t, "response.created", read().Get("type").Str)
		event := read()
		require.Equal(t, gjson.Get(partial, "type").Str, event.Get("type").Str)
		require.Equal(t, gjson.Get(partial, "delta").Str, event.Get("delta").Str)
		require.Equal(t, gjson.Get(partial, "item.call_id").Str, event.Get("item.call_id").Str)
		require.Equal(t, "response.failed", read().Get("type").Str)
	} else {
		final := read()
		require.Equal(t, "resp_retry", final.Get("response.id").Str, final.Raw)
		require.Equal(t, "response.completed", final.Get("type").Str)
		write(toolRetryFollowUp)
		require.Equal(t, "resp_follow_up", read().Get("response.id").Str)
	}
	require.NoError(t, conn.Close(coderws.StatusNormalClosure, "done"))
	u.mu.Lock()
	defer u.mu.Unlock()
	if partial != "" {
		require.Len(t, u.requests, 2)
		return
	}
	require.Len(t, u.requests, 4)
	followUp := gjson.Get(u.requests[3], "input").Array()
	require.NotEmpty(t, followUp)
	require.Equal(t, "follow up", followUp[len(followUp)-1].Get("content").Str)
	retried := gjson.Parse(u.requests[2])
	require.False(t, retried.Get("previous_response_id").Exists())
	require.Equal(t, nextModel, retried.Get("model").Str)
	require.Len(t, retried.Get("input").Array(), 4, retried.Raw)
	require.Equal(t, "read fixture", retried.Get("input.0.content").Str)
	require.Equal(t, "looking now", retried.Get("input.1.content.0.text").Str)
	require.JSONEq(t, toolRetryCall, retried.Get("input.2").Raw)
	require.JSONEq(t, toolRetryResult, retried.Get("input.3").Raw)
	var tokens []int
	for range 3 {
		select {
		case log := <-usage.created:
			if log.InputTokens == 11 {
				require.Equal(t, nextModel, log.RequestedModel)
			}
			tokens = append(tokens, log.InputTokens)
		case <-ctx.Done():
			t.Fatal("missing successful turn usage")
		}
	}
	require.ElementsMatch(t, []int{7, 11, 13}, tokens)
	require.Empty(t, usage.created)
}
