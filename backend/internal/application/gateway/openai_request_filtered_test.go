//go:build unit

package gateway

import (
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIRequestFilteredGrammar(t *testing.T) {
	for _, body := range []string{
		`{"error":{"code":"request_filtered"}}`,
		`{"error":{"code":"request_rejected","type":"new_api_error","param":"","message":"请求被策略拒绝 (code: request_filtered) (request id: example123)"}}`,
		`{"error":{"code":"request_filtered","type":"invalid_request_error","param":null,"message":"Request filtered"}}`,
		`{"error":{"type":"new_api_error","message":"请求被策略拒绝 (code: request_filtered) (request id: example123)"}}`,
		`{"error":{"type":"new_api_error","message":"请求被策略拒绝 (code: request_filtered)"}}`,
	} {
		require.True(t, isOpenAIRequestFiltered([]byte(body)), body)
	}
	for _, body := range []string{
		`{"error":{"message":"request_filtered"}}`,
		`{"error":{"code":"request_rejected","type":"new_api_error","param":"","message":"请求被策略拒绝 (code: content_filter)"}}`,
		`{"error":{"code":"request_rejected","type":"new_api_error","param":"","message":"请求被策略拒绝 (code: request_filtered) extra"}}`,
		`{"error":{"code":"request_rejected","type":"invalid_request_error","param":"","message":"请求被策略拒绝 (code: request_filtered)"}}`,
		`{"error":{"code":"request_rejected","type":"new_api_error"}}`,
		`{"error":{"type":"invalid_request_error","message":"请求被策略拒绝 (code: request_filtered)"}}`,
		`{"error":{"type":"new_api_error","message":"请求被策略拒绝 (code: request_filtered)."}}`,
		`{"error":{"type":"new_api_error","message":"请求被策略拒绝 (code: request_filtered) (request id: example123) extra"}}`,
		`{"error":{"type":"new_api_error","message":"请求被策略拒绝 (code: request_filtered)","code":"cyber_policy"}}`,
		`{"error":{"code":"request_filtered","code":"content_filter"}}`,
		`{"error":{"code":"request_filtered","type":"content_policy_violation"}}`,
		`{"error":{"code":"request_filtered","message":"content moderation failed"}}`,
		`{"error":{"code":"request_filtered","message":"上下文超长"}}`,
		`{"error":{"type":"new_api_error","message":"内容审核失败 (code: request_filtered)"}}`,
		`{"error":{"code":"request_filtered","param":"input"}}`,
		`{"error":{"code":"request_filtered"},"code":"cyber_policy"}`,
		`{"error":{"code":"request_filtered"}} trailing`,
	} {
		require.False(t, isOpenAIRequestFiltered([]byte(body)), body)
	}
}

func TestOpenAIRequestFilteredReplay(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	body := []byte(`{"model":"example","store":false,"input":[{"role":"user","content":[{"type":"input_text","text":"hello"}]}]}`)
	require.True(t, OpenAIRequestFilteredReplaySafe(c, body))
	for _, raw := range []string{
		`{"input":"hello","previous_response_id":"resp_one"}`,
		`{"input":"hello","model":"gpt-image-1"}`,
		`{"input":"hello","conversation":"conv_one"}`,
		`{"input":"hello","background":true}`,
		`{"input":"hello","instructions":{"encrypted_content":"opaque"}}`,
		`{"input":"hello","client_metadata":{"user":"example"}}`,
		`{"input":"hello","tools":[{"type":"file_search"}]}`,
		`{"input":[{"type":"reasoning","encrypted_content":"opaque"}]}`,
		`{"input":[{"type":"item_reference","id":"msg_one"}]}`,
		`{"input":[{"role":"user","content":[{"type":"input_file","file_id":"file_one"}]}]}`,
		`{"input":[{"role":"assistant","content":"hello","id":"msg_one"}]}`,
		`{"input":"hello","input":[{"type":"function_call_output"}]}`,
	} {
		require.False(t, OpenAIRequestFilteredReplaySafe(c, []byte(raw)), raw)
	}
	ops.MarkResponseCommitted(c)
	require.False(t, OpenAIRequestFilteredReplaySafe(c, body))
}

func TestRequestFilteredAdmission(t *testing.T) {
	g := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}
	cfg := &config.Config{}
	s := &OpenAIGatewayService{cfg: cfg}
	a := newOpenAIRejectedFieldTestAccount()
	a.GroupIDs = []int64{g.ID}
	a.Credentials["pool_mode"] = true
	require.Empty(t, s.OpenAIRequestFilteredHost(a))
	cfg.Gateway.OpenAIRequestFilteredHosts = []string{"compat.example"}
	require.Equal(t, "compat.example", s.OpenAIRequestFilteredHost(a))
	require.True(t, s.CanForwardOpenAIRequestFilteredRetry(t.Context(), g, a, a, "gpt-5.4", ""))
	b := *a
	b.GroupIDs = []int64{8}
	require.False(t, s.CanForwardOpenAIRequestFilteredRetry(t.Context(), g, a, &b, "gpt-5.4", ""))
	for _, url := range []string{"http://compat.example", "https://user@compat.example", "https://compat.example.invalid", "https://compat.example?q=1"} {
		a.Credentials["base_url"] = url
		require.Empty(t, s.OpenAIRequestFilteredHost(a))
	}
}
