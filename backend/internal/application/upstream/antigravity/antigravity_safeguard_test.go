package antigravity

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAntigravityForwardUpstream_MarksClaudeSafeguardOn400AndSSEError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("http_400_safeguard", func(t *testing.T) {
		resp := &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(
				`{"type":"error","error":{"type":"invalid_request_error","message":"This request triggered cyber-related safeguards (https://www.anthropic.com/legal/aup)."}}`,
			)),
		}
		svc := newAntigravityTestService(&config.Config{})
		svc.httpUpstream = &testutil.HttpUpstreamRecorder{Resp: resp}
		account := &domain.Account{
			ID:       91,
			Name:     "ag-apikey",
			Platform: domain.PlatformAntigravity,
			Type:     domain.AccountTypeAPIKey,
			Credentials: map[string]any{
				"base_url": "https://upstream.example",
				"api_key":  "test-key",
			},
		}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

		_, err := svc.ForwardUpstream(context.Background(), c, account, []byte(`{"model":"claude-opus-4-6","messages":[{"role":"user","content":"hi"}]}`))
		require.NoError(t, err)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		mark := gatewayprotocol.GetOpsCyberPolicy(c)
		require.NotNil(t, mark)
		require.Equal(t, "claude_safeguard:cyber", mark.EffectiveCategory())
		require.Equal(t, domain.PlatformAntigravity, mark.EffectiveProvider(""))
	})

	t.Run("sse_inband_safeguard_error", func(t *testing.T) {
		sseStream := strings.Join([]string{
			`event: message_start`,
			`data: {"type":"message_start","message":{"usage":{"input_tokens":25}}}`,
			``,
			`event: error`,
			`data: {"type":"error","error":{"type":"invalid_request_error","message":"Output blocked by content filtering policy"}}`,
			``,
		}, "\n")
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(sseStream)),
		}
		svc := newAntigravityTestService(&config.Config{})
		svc.httpUpstream = &testutil.HttpUpstreamRecorder{Resp: resp}
		account := &domain.Account{
			ID:       92,
			Name:     "ag-apikey-stream",
			Platform: domain.PlatformAntigravity,
			Type:     domain.AccountTypeAPIKey,
			Credentials: map[string]any{
				"base_url": "https://upstream.example",
				"api_key":  "test-key",
			},
		}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

		_, err := svc.ForwardUpstream(context.Background(), c, account, []byte(`{"model":"claude-opus-4-6","stream":true,"messages":[{"role":"user","content":"hi"}]}`))
		require.NoError(t, err)
		mark := gatewayprotocol.GetOpsCyberPolicy(c)
		require.NotNil(t, mark)
		require.Equal(t, "claude_safeguard:content_filter", mark.EffectiveCategory())
		require.Equal(t, 25, mark.UpstreamInTok)
	})
}

func TestAntigravityPassthroughRecordsSentModel(t *testing.T) {
	svc := newAntigravityTestService(&config.Config{})
	svc.httpUpstream = &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"type":"message","model":"claude-sonnet-4","content":[],"usage":{"input_tokens":5}}`))}}
	account := &domain.Account{ID: 82, Platform: domain.PlatformAntigravity, Type: domain.AccountTypeUpstream, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://example.test"}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	result, err := svc.ForwardUpstream(t.Context(), c, account, []byte(`{"model":"claude-sonnet-4","messages":[{"role":"user","content":"hi"}]}`))
	require.NoError(t, err)
	require.True(t, result.HTTPPassthrough)
	require.Equal(t, "claude-sonnet-4", result.UpstreamModel)
}
