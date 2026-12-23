//go:build unit

package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStreamUsageLimitUses429AndRegularSwitchBudget(t *testing.T) {
	svc := &OpenAIGatewayService{}
	account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	for range gatewayprotocol.OpenAIOAuth429StormThreshold {
		svc.recordOpenAIOAuth429()
	}
	for _, frame := range []string{
		`{"type":"response.failed","response":{"error":{"code":"usage_limit_reached"}}}`,
		`{"type":"error","error":{"type":"usage_limit_reached"}}`,
	} {
		require.Equal(t, 429, OpenAIStreamFailedEventSemanticStatus([]byte(frame), ""))
		failover := svc.newOpenAIStreamFailoverError(nil, account, false, "", []byte(frame), "exhausted")
		require.Equal(t, 429, failover.StatusCode)
		require.True(t, failover.StreamUsageLimitReached)
		require.False(t, failover.RetryableOnSameAccount)
		require.False(t, svc.ShouldStopOpenAIOAuth429Failover(account, failover, 4, &OpenAIOAuth429FailoverState{}))
	}
	require.True(t, svc.ShouldStopOpenAIOAuth429Failover(account, &domain.UpstreamFailoverError{StatusCode: 429}, 4, &OpenAIOAuth429FailoverState{}))
	require.Equal(t, 401, OpenAIStreamFailedEventSemanticStatus([]byte(`{"status":401,"error":{"code":"usage_limit_reached"}}`), ""))
	require.Equal(t, 502, OpenAIStreamFailedEventSemanticStatus([]byte(`{"error":{"message":"usage_limit_reached"}}`), ""))
}

func TestStreamUsageLimitTypeCoolsWithoutDisabling(t *testing.T) {
	for index, customCodes := range []any{nil, []any{float64(429)}, []any{float64(401)}} {
		repo := &testutil.RateLimitAccountRepoStub{}
		policy := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](policy)}
		credentials := map[string]any{}
		if customCodes != nil {
			credentials["custom_error_codes_enabled"] = true
			credentials["custom_error_codes"] = customCodes
		}
		account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: credentials}
		var state openAIStreamRuleState
		state.apply(svc, nil, account, []byte(`{"type":"error","error":{"type":"usage_limit_reached"}}`), "")
		require.Zero(t, repo.SetErrorCalls)
		if index < 2 {
			require.Equal(t, 1, repo.RateLimitedCalls)
		} else {
			require.Zero(t, repo.RateLimitedCalls)
		}
	}
}

func TestChatErrorAfterKeepaliveKeepsSSEEnvelope(t *testing.T) {
	c, rec := newNonStreamingFailoverContext(t)
	c.Header("Content-Type", "text/event-stream")
	n, _ := io.WriteString(c.Writer, ":\n\n")
	recordOpenAIStreamKeepaliveBytes(c, n)
	writeChatCompletionsError(c, 400, "invalid_request_error", "bad request")
	require.Equal(t, 200, rec.Code)
	require.Equal(t, ":\n\ndata: {\"error\":{\"message\":\"bad request\",\"type\":\"invalid_request_error\"}}\n\n", rec.Body.String())
	require.True(t, ops.IsResponseCommitted(c))
}

func TestAnthropicPingDoesNotSetFirstToken(t *testing.T) {
	const model = "claude-sonnet-4"
	gw := newStreamingResponseTestGatewayService()
	oa := &OpenAIGatewayService{cfg: &config.Config{}}
	account := &domain.Account{ID: 1}
	for name, run := range map[string]func(*gin.Context, *http.Response, time.Time) (*int, error){
		"messages": func(c *gin.Context, r *http.Response, start time.Time) (*int, error) {
			result, err := gw.HandleStreamingResponse(context.Background(), r, c, account, start, model, model, false)
			if result == nil {
				return nil, err
			}
			return result.firstTokenMs, err
		},
		"responses": func(c *gin.Context, r *http.Response, start time.Time) (*int, error) {
			result, err := gw.handleResponsesStreamingResponse(r, c, model, model, nil, start, apicompat.ResponsesClientToolMapping{})
			if result == nil {
				return nil, err
			}
			return result.FirstTokenMs, err
		},
		"native-chat": func(c *gin.Context, r *http.Response, start time.Time) (*int, error) {
			result, err := oa.handleCCStreamingFromNativeAnthropic(r, c, model, model, model, nil, start, false)
			if result == nil {
				return nil, err
			}
			return result.FirstTokenMs, err
		},
		"native-responses": func(c *gin.Context, r *http.Response, start time.Time) (*int, error) {
			result, err := oa.handleResponsesStreamingFromNativeAnthropic(r, c, model, model, model, nil, start, apicompat.ResponsesClientToolMapping{})
			if result == nil {
				return nil, err
			}
			return result.FirstTokenMs, err
		},
		"native-messages": func(c *gin.Context, r *http.Response, start time.Time) (*int, error) {
			result, err := oa.handleNativeAnthropicStreamingResponse(context.Background(), r, c, account, model, model, model, nil, start)
			if result == nil {
				return nil, err
			}
			return result.FirstTokenMs, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			pr, pw := io.Pipe()
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer pw.Close()
				_, _ = io.WriteString(pw, "event: ping\ndata: {\"type\":\"ping\"}\n\n")
				time.Sleep(50 * time.Millisecond)
				_, _ = io.WriteString(pw, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m\",\"model\":\"claude-sonnet-4\",\"usage\":{\"input_tokens\":3}}}\n\nevent: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"hello\"}}\n\nevent: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":7}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
			}()
			first, err := run(c, &http.Response{StatusCode: 200, Header: http.Header{}, Body: pr}, time.Now())
			_ = pr.Close()
			<-done
			require.NoError(t, err)
			require.NotNil(t, first)
			require.GreaterOrEqual(t, *first, 40)
			require.Contains(t, rec.Body.String(), "hello")
		})
	}
}

func TestUsageLimitRecognitionDoesNotMatchText(t *testing.T) {
	for _, body := range []string{`{"error":{"message":"usage_limit_reached"}}`, `usage_limit_reached`, `{"input":"usage_limit_reached"}`} {
		require.False(t, gatewayprotocol.IsOpenAIUsageLimitReachedError([]byte(body)))
	}
	require.True(t, gatewayprotocol.IsOpenAIUsageLimitReachedError([]byte(`{"error":{"type":" USAGE_LIMIT_REACHED "}}`)))
}
