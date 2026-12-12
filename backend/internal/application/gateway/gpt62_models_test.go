//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPT62ChatForwardingStreamsAndReasoning(t *testing.T) {

	for _, model := range []string{"gpt-6.3-astra", "gpt-6.3-astra-healthcare", "gpt-6.2-astra", "gpt-6.2-sol"} {
		for _, viaResponses := range []bool{false, true} {
			for _, stream := range []bool{false, true} {
				for _, effort := range []string{"none", "minimal", "max"} {
					t.Run(fmt.Sprintf("%s/responses=%t/stream=%t/%s", model, viaResponses, stream, effort), func(t *testing.T) {
						response := fmt.Sprintf(`{"id":"chatcmpl_gpt62","object":"chat.completion","model":%q,"service_tier":"default","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"delta":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":2,"total_tokens":13}}`, model)
						contentType := "application/json"
						if viaResponses {
							response = fmt.Sprintf(`{"id":"resp_gpt62","object":"response","model":%q,"service_tier":"default","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":11,"output_tokens":2,"total_tokens":13}}`, model)
							response = "data: {\"type\":\"response.completed\",\"response\":" + response + "}\n\ndata: [DONE]\n\n"
							contentType = "text/event-stream"
						} else if stream {
							response = "data: " + response + "\n\ndata: [DONE]\n\n"
							contentType = "text/event-stream"
						}
						upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{contentType}}, Body: io.NopCloser(strings.NewReader(response))}}
						svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
						account := rawChatCompletionsTestAccount()
						account.Credentials["model_mapping"] = map[string]any{"alias": model}
						account.Extra = map[string]any{"openai_responses_supported": viaResponses}
						body, err := json.Marshal(map[string]any{"model": "alias", "stream": stream, "service_tier": "ultrafast", "reasoning_effort": effort,
							"temperature": 0.3, "top_p": 0.9, "logprobs": true, "top_logprobs": 2, "messages": []map[string]string{{"role": "user", "content": "hello"}}})
						require.NoError(t, err)
						rec := httptest.NewRecorder()
						c, _ := gin.CreateTestContext(rec)
						c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(string(body)))
						result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
						require.NoError(t, err)
						require.Equal(t, 200, rec.Code)
						require.Equal(t, model, gjson.GetBytes(upstream.LastBody, "model").String())
						path := "reasoning_effort"
						if viaResponses {
							path = "reasoning.effort"
						}
						wantEffort := effort
						if effort != "max" {
							wantEffort = "low"
						}
						require.Equal(t, wantEffort, gjson.GetBytes(upstream.LastBody, path).String())
						for _, field := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
							require.False(t, gjson.GetBytes(upstream.LastBody, field).Exists(), field)
						}
						require.NotNil(t, result.ReasoningEffort)
						require.Equal(t, wantEffort, *result.ReasoningEffort)
						require.NotNil(t, result.Usage.ServiceTier)
						require.Equal(t, "default", *result.Usage.ServiceTier, "actual upstream tier must win over requested Ultrafast")
						require.Equal(t, 11, result.Usage.InputTokens)
						require.Equal(t, 2, result.Usage.OutputTokens)
					})
				}
			}
		}
	}
}

func TestGPT62ResponsesShapeOnChatURLPreservesReasoningPrefix(t *testing.T) {

	for _, model := range []string{"gpt-6.3-astra", "gpt-6.3-astra-healthcare", "gpt-6.2-astra", "gpt-6.2-sol"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", model, stream), func(t *testing.T) {
				terminal := fmt.Sprintf(`{"type":"response.completed","response":{"id":"resp_gpt62","object":"response","model":%q,"status":"completed","service_tier":"default","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":11,"output_tokens":2}}}`, model)
				upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200,
					Header: http.Header{"Content-Type": []string{"text/event-stream"}},
					Body:   io.NopCloser(strings.NewReader("data: " + terminal + "\n\ndata: [DONE]\n\n"))}}
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
				account := rawChatCompletionsTestAccount()
				account.Extra = map[string]any{"openai_responses_supported": true}
				body := []byte(fmt.Sprintf(`{"model":%q,"stream":%t,"instructions":"keep stable","service_tier":"ultrafast","reasoning":{"effort":"none"},"temperature":0.3,"top_p":0.9,"top_logprobs":2,"include":["message.output_text.logprobs","reasoning.encrypted_content"],"input":[{"type":"reasoning","id":"rs_prefix","encrypted_content":"opaque-prefix"},{"role":"user","content":"hello"}]}`, model, stream))
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(string(body)))
				result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
				require.NoError(t, err)
				require.Equal(t, "low", gjson.GetBytes(upstream.LastBody, "reasoning.effort").String())
				require.JSONEq(t, `["reasoning.encrypted_content"]`, gjson.GetBytes(upstream.LastBody, "include").Raw)
				require.Equal(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(upstream.LastBody, "input").Raw)
				require.Equal(t, "keep stable", gjson.GetBytes(upstream.LastBody, "instructions").String())
				for _, field := range []string{"temperature", "top_p", "top_logprobs"} {
					require.False(t, gjson.GetBytes(upstream.LastBody, field).Exists())
				}
				require.NotNil(t, result.Usage.ServiceTier)
				require.Equal(t, "default", *result.Usage.ServiceTier)
			})
		}
	}
}

func TestGPT62AnthropicForwardingReasoningAndActualTier(t *testing.T) {

	for _, model := range []string{"gpt-6.3-astra", "gpt-6.3-astra-healthcare", "gpt-6.2-astra", "gpt-6.2-sol"} {
		for _, stream := range []bool{false, true} {
			for _, disabled := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/stream=%t/disabled=%t", model, stream, disabled), func(t *testing.T) {
					terminal := fmt.Sprintf(`{"type":"response.completed","response":{"id":"resp_gpt62","model":%q,"status":"completed","service_tier":"default","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":11,"output_tokens":2}}}`, model)
					upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200,
						Header: http.Header{"Content-Type": []string{"text/event-stream"}},
						Body:   io.NopCloser(strings.NewReader("data: " + terminal + "\n\ndata: [DONE]\n\n"))}}
					svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
					account := rawChatCompletionsTestAccount()
					account.Credentials["model_mapping"] = map[string]any{"alias": model}
					account.Extra = map[string]any{"openai_responses_supported": true}
					request := map[string]any{"model": "alias", "max_tokens": 128, "stream": stream,
						"temperature": 0.3, "top_p": 0.9, "output_config": map[string]string{"effort": "max"},
						"messages": []map[string]string{{"role": "user", "content": "hello"}}}
					if disabled {
						request["thinking"] = map[string]string{"type": "disabled"}
					}
					body, err := json.Marshal(request)
					require.NoError(t, err)
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(body)))
					result, err := svc.ForwardAsAnthropic(context.Background(), c, account, body, "", "")
					require.NoError(t, err)
					wantEffort := "max"
					if disabled {
						wantEffort = "low"
					}
					require.Equal(t, wantEffort, gjson.GetBytes(upstream.LastBody, "reasoning.effort").String())
					require.False(t, gjson.GetBytes(upstream.LastBody, "temperature").Exists())
					require.False(t, gjson.GetBytes(upstream.LastBody, "top_p").Exists())
					require.NotNil(t, result.Usage.ServiceTier)
					require.Equal(t, "default", *result.Usage.ServiceTier)
				})
			}
		}
	}
}
