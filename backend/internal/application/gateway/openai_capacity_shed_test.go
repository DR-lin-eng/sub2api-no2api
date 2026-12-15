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

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIMessageOnlyCapacityShedIsRequestScoped(t *testing.T) {
	body := []byte(`{"error":{"message":"Our servers are currently overloaded. Please try again later."}}`)
	failoverErr := gatewayprotocol.NewOpenAIUpstreamFailoverError(
		http.StatusBadGateway,
		http.Header{"X-Request-Id": []string{"rid-message-only"}},
		body,
		"",
		false,
	)

	require.True(t, gatewayprotocol.IsOpenAITransientProcessingError(http.StatusBadGateway, "", body))
	require.True(t, failoverErr.RetryableOnSameAccount)
	require.Equal(t, domain.GatewayFailureScopeRequest, failoverErr.Scope)
	require.False(t, failoverErr.ShouldReportAccountScheduleFailure())
	(&GatewayService{}).TempUnscheduleRetryableError(context.Background(), 1, failoverErr)
}

func TestOpenAIPassthroughOverloadRejectionFormats(t *testing.T) {
	const message = "Our servers are currently overloaded. Please try again later."
	for _, rejection := range []string{message, `{"detail":"` + message + `"}`} {
		require.True(t, shouldFailoverOpenAIPassthroughResponse(nil, http.StatusBadRequest, []byte(rejection)))
	}
	body := []byte(`{"error":{"type":"invalid_request_error","message":"Invalid input"},"input":"` + message + `"}`)
	require.False(t, shouldFailoverOpenAIPassthroughResponse(nil, http.StatusBadRequest, body))
}

func TestOpenAIFlatOverloadPreservesOnlyRetryHintsUntilProjection(t *testing.T) {
	payload := []byte(`{"type":"error","message":"Our servers are currently overloaded. Please try again later.","headers":{"retry-after":"326","other":"private"}}`)
	normalized, changed := normalizeOpenAIResponsesErrorEvent(payload)
	require.True(t, changed)
	require.NotContains(t, string(normalized), "private")
	require.Equal(t, 326*time.Second, gatewayprotocol.OpenAIUpstreamRetryAfterDelay(nil, normalized))
	projected, changed := sanitizeOpenAIResponseFailedEventForClient(normalized, "response.failed", true)
	require.True(t, changed)
	require.NotContains(t, string(projected), "retry-after")
	require.Contains(t, string(projected), `"code":"server_error"`)
}

func TestOpenAIStreamMetadataAndMessageOnlyCapacityShedFailOverBeforeOutput(t *testing.T) {

	largeMetadata := strings.Repeat("x", appbilling.OpenAIStreamPreOutputBufferLimit+1024)
	stream := strings.Join([]string{
		`data: {"type":"response.created","response":{"id":"resp_1","metadata":{"padding":"` + largeMetadata + `"}}}`,
		"",
		`data: {"type":"response.output_item.added","item":{"type":"reasoning","summary":[]}}`,
		"",
		`data: {"type":"error","error":{"type":"service_unavailable_error","message":"Our servers are currently overloaded. Please try again later."}}`,
		"",
	}, "\n")

	tests := []struct {
		name string
		run  func(*OpenAIGatewayService, *gin.Context, *http.Response, *domain.Account) error
	}{
		{
			name: "native",
			run: func(svc *OpenAIGatewayService, c *gin.Context, resp *http.Response, account *domain.Account) error {
				_, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
				return err
			},
		},
		{
			name: "passthrough",
			run: func(svc *OpenAIGatewayService, c *gin.Context, resp *http.Response, account *domain.Account) error {
				_, err := svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}}}
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			resp := &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"X-Request-Id": []string{"rid-capacity"}},
				Body:       io.NopCloser(strings.NewReader(stream)),
			}
			account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Name: "capacity"}

			err := tt.run(svc, c, resp, account)
			var failoverErr *domain.UpstreamFailoverError
			require.ErrorAs(t, err, &failoverErr)
			require.True(t, failoverErr.RetryableOnSameAccount)
			require.Equal(t, domain.GatewayFailureScopeRequest, failoverErr.Scope)
			require.False(t, c.Writer.Written())
			require.Empty(t, recorder.Body.String())
		})
	}
}

func TestProxyOpenAIWSHTTPBridgeTurnStagesMetadataBeforeMessageOnlyCapacityShed(t *testing.T) {

	body := strings.Join([]string{
		`data: {"type":"response.created","response":{"id":"resp_shed"}}`,
		"",
		`data: {"type":"response.in_progress","response":{"id":"resp_shed"}}`,
		"",
		`data: {"type":"response.failed","response":{"id":"resp_shed","status":"failed","error":{"message":"Our servers are currently overloaded. Please try again later."}}}`,
		"",
	}, "\n")
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"X-Request-Id": []string{"rid-ws-capacity"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &domain.Account{ID: 2, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Concurrency: 1}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
	payload := []byte(`{"type":"response.create","model":"gpt-5","input":"hi"}`)
	var writes [][]byte

	result, err := svc.proxyOpenAIWSHTTPBridgeTurn(
		context.Background(), c, account, "sk-test", payload, len(payload),
		"gpt-5", "", "", "", "", 1,
		func(message []byte) error {
			writes = append(writes, append([]byte(nil), message...))
			return nil
		},
	)

	require.Nil(t, result)
	var failoverErr *domain.UpstreamFailoverError
	require.True(t, errors.As(err, &failoverErr))
	require.True(t, failoverErr.RetryableOnSameAccount)
	require.Equal(t, domain.GatewayFailureScopeRequest, failoverErr.Scope)
	require.Empty(t, writes)
}
