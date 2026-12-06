//go:build unit

package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGPT61And62ChatOnlyToolGateUsesMappedModel(t *testing.T) {

	for _, model := range []string{"gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-sol", "gpt-6.1-terra"} {
		for _, entry := range []string{"chat", "responses", "messages"} {
			t.Run(model+"/"+entry, func(t *testing.T) {
				account := rawChatCompletionsTestAccount()
				account.Credentials["model_mapping"] = map[string]any{"alias": model}
				upstream := &testutil.HttpUpstreamRecorder{}
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
				body := []byte(`{"model":"alias","messages":[{"role":"user","content":"hi"}],"input":"hi","tools":[{"type":"function","name":"lookup","function":{"name":"lookup","parameters":{}},"input_schema":{}}]}`)
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest("POST", "/fixture", bytes.NewReader(body))
				var err error
				switch entry {
				case "chat":
					_, err = svc.forwardAsRawChatCompletionsWithStartTime(context.Background(), c, account, body, "", time.Now())
				case "responses":
					_, err = svc.forwardResponsesViaRawChatCompletions(context.Background(), c, account, body, time.Now())
				case "messages":
					_, err = svc.forwardAnthropicViaRawChatCompletions(context.Background(), c, account, body, "")
				}
				require.Error(t, err)
				require.Contains(t, err.Error(), "requires Responses")
				require.Empty(t, upstream.Requests)
			})
		}
	}
}

func TestGrokResponsesPropagateAuditForJSONAndSSE(t *testing.T) {

	for _, stream := range []bool{false, true} {
		body := []byte(fmt.Sprintf(`{"model":"grok-4.5","input":"hello","stream":%t}`, stream))
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/responses", bytes.NewReader(body))
		gatewayprotocol.BeginUpstreamResponseModelObservation(c)
		response := `{"id":"resp_fixture","model":"grok-4.6","status":"completed","output":[],"usage":{"input_tokens":100,"output_tokens":1}}`
		contentType := "application/json"
		if stream {
			contentType = "text/event-stream"
			response = "data: {\"type\":\"response.created\",\"response\":{\"model\":\"grok-4.5\"}}\n\ndata: {\"type\":\"response.completed\",\"response\":" + response + "}\n\n"
		}
		upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{contentType}}, Body: io.NopCloser(strings.NewReader(response))}}
		account := &domain.Account{ID: 1, Platform: domain.PlatformGrok, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://api.x.ai"}, Concurrency: 1}
		result, err := (&OpenAIGatewayService{httpUpstream: upstream}).forwardGrokResponses(context.Background(), c, account, body, "grok-4.5", stream, time.Now())
		require.NoError(t, err)
		require.Equal(t, "grok-4.6", result.UpstreamResponseModel)
		require.Equal(t, stream, result.UpstreamResponseModelConflict)
	}
}
