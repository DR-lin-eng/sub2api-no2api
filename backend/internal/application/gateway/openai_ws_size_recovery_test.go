package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIWSSizeHTTPRecoveryGuards(t *testing.T) {

	for _, tc := range []string{"normal", "cancelled", "output delivered", "terminal written", "native WS ingress", "incremental enforced", "original store true", "disabled"} {
		t.Run(tc, func(t *testing.T) {
			svc := &OpenAIGatewayService{cfg: &config.Config{}}
			svc.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
			account := &domain.Account{ID: 17, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			ctx := context.Background()
			body := []byte(`{"input":"full history","store":false}`)
			original := body
			switch tc {
			case "cancelled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			case "output delivered":
				_, err := c.Writer.WriteString("data: already delivered\n\n")
				require.NoError(t, err)
			case "terminal written":
				ops.MarkResponseCommitted(c)
			case "native WS ingress":
				SetOpenAIClientTransport(c, OpenAIClientTransportWS)
			case "incremental enforced":
				c.Set(codexSimulationAttemptContextKey, &codexSimulationAttempt{continuation: &codexContinuationAttempt{mode: appsettings.CodexContinuationEnforce, classification: gatewayprotocol.CodexContinuationClassification{Kind: gatewayprotocol.CodexContinuationIncremental}}})
			case "original store true":
				original = []byte(`{"input":"full history","store":true}`)
			case "disabled":
				svc.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = false
			}
			got := svc.prepareOpenAIWSHTTPFallback(ctx, c, account, openaiws.WrapOpenAIWSFallback("message_too_big", errors.New("close 1009")), body, original)
			require.Equal(t, tc == "normal", got)
		})
	}
}

func TestOpenAIWSSizeHTTPThresholdAndRetryBudget(t *testing.T) {

	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	svc.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
	svc.cfg.Gateway.OpenAIWS.HTTPBridgeThresholdBytes = 1024
	account := &domain.Account{ID: 18, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	small := []byte(`{"input":"hello","store":false}`)
	large := []byte(`{"input":"` + strings.Repeat("x", 1024) + `","store":false}`)
	require.False(t, svc.shouldBypassOpenAIWSForSize(context.Background(), c, account, small, small))
	require.True(t, svc.shouldBypassOpenAIWSForSize(context.Background(), c, account, large, large))
	svc.markOpenAIWSHTTPRecovery(c, account, small, "ws_message_too_big_http")
	require.True(t, svc.shouldBypassOpenAIWSForSize(context.Background(), c, account, small, small), "reselecting the same account must not replenish its WS attempt")
	other := &domain.Account{ID: 19, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	require.False(t, svc.shouldBypassOpenAIWSForSize(context.Background(), c, other, small, small))
}

func TestOpenAIWSInlineImageHTTPRouting(t *testing.T) {

	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	svc.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
	account := &domain.Account{ID: 20, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"inline image", `{"input":[{"role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}]}]}`, false},
		{"hosted image tool", `{"input":[{"role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}]}],"tools":[{"type":"image_generation"}]}`, false},
		{"hosted MCP tool", `{"input":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}],"tools":[{"type":"mcp"}]}`, false},
		{"explicit storage", `{"input":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}],"store":true}`, false},
		{"legacy image URL", `{"input":[{"content":[{"type":"image_url","image_url":{"url":"DATA:IMAGE/JPEG;base64,AQID"}}]}]}`, false},
		{"paired image tool output", `{"input":[{"type":"function_call","call_id":"c"},{"type":"function_call_output","call_id":"c","output":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}]}]}`, false},
		{"remote image", `{"input":[{"type":"input_image","image_url":"https://example.com/photo.png"}]}`, false},
		{"file reference", `{"input":[{"type":"input_image","file_id":"file_image"}]}`, false},
		{"text mentions data URL", `{"input":[{"content":[{"type":"input_text","text":"data:image/png;base64,AQID"}]}]}`, false},
		{"tool declaration mentions image", `{"input":"hello","tools":[{"type":"function","parameters":{"type":"input_image","image_url":"data:image/png;base64,AQID"}}]}`, false},
		{"incremental image", `{"previous_response_id":"resp_previous","input":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}]}`, false},
		{"unpaired image tool output", `{"input":[{"type":"function_call_output","call_id":"missing","output":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}]}]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(tc.body)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			require.Equal(t, tc.want, svc.shouldBypassOpenAIWSForSize(context.Background(), c, account, body, body))
			require.Equal(t, tc.want, svc.shouldBridgeOpenAIWSHTTP(account, body, ""))
			require.Equal(t, tc.want, svc.shouldBridgeOpenAIWSPassthroughFirstMessage(account, body))
		})
	}
	image := []byte(`{"input":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}]}`)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	svc.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = false
	svc.cfg.Gateway.OpenAIWS.WSMaxRequestBytes = 1
	require.False(t, svc.shouldBypassOpenAIWSForSize(context.Background(), c, account, image, image))
	require.False(t, svc.shouldBridgeOpenAIWSHTTP(account, image, ""))
	require.False(t, svc.shouldBridgeOpenAIWSPassthroughFirstMessage(account, image))
}

func TestOpenAIWSInitialRoutingDoesNotRelaxReplaySafety(t *testing.T) {

	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	svc.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
	svc.cfg.Gateway.OpenAIWS.WSMaxRequestBytes = 1
	account := &domain.Account{ID: 21, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	for _, field := range []string{`"store":true`, `"background":true`, `"conversation":"conv_1"`, `"tools":[{"type":"image_generation"}]`, `"tools":[{"type":"mcp"}]`} {
		t.Run(field, func(t *testing.T) {
			body := []byte(`{"input":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}],` + field + `}`)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			require.True(t, svc.shouldBypassOpenAIWSForSize(context.Background(), c, account, body, body))
			require.False(t, svc.prepareOpenAIWSHTTPFallback(context.Background(), c, account, openaiws.WrapOpenAIWSFallback("message_too_big", errors.New("close 1009")), body, body))
		})
	}
}
