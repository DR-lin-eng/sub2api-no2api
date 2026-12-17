package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	testCodexAdditionalToolsUUIDID    = "at_01a27eae-8199-71c3-b9ca-174bb9204d26"
	testCodexAdditionalToolsCompactID = "at_01a27eae819971c3b9ca174bb9204d26"
)

// OAuth WebSocket frames keep Codex's hyphenated additional_tools ids (and the
// matching item_reference ids); the HTTP compatibility path still compacts them.
func TestOpenAIWSCompatibilityKeepsAdditionalToolsIDs(t *testing.T) {
	body := []byte(`{"type":"response.create","model":"gpt-5.5","previous_response_id":"resp_prewarm","input":[` +
		`{"type":"additional_tools","id":"` + testCodexAdditionalToolsUUIDID + `","role":"developer","tools":[{"type":"namespace","name":"functions","description":"","tools":[{"type":"custom","name":"exec","description":"run"}]}]},` +
		`{"type":"item_reference","id":"` + testCodexAdditionalToolsUUIDID + `"},` +
		`{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}

	for _, websocket := range []bool{true, false} {
		for _, kind := range []string{domain.AccountTypeOAuth, domain.AccountTypeAPIKey} {
			account.Type = kind
			out, _, err := normalizeOAuthReplay(body, account, false, true, websocket)
			require.NoError(t, err)
			want := testCodexAdditionalToolsUUIDID
			if !websocket && kind == domain.AccountTypeOAuth {
				want = testCodexAdditionalToolsCompactID
			}
			require.Equal(t, want, gjson.GetBytes(out, "input.0.id").String())
			require.Equal(t, want, gjson.GetBytes(out, "input.1.id").String())
		}
	}
}

// A WebSocket frame bridged to HTTP gets the HTTP compaction of
// additional_tools ids again for OAuth accounts; API-key accounts are untouched.
func TestOpenAIWSHTTPBridgeCompactsAdditionalToolsIDsForOAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payload := []byte(`{"type":"response.create","model":"gpt-5.5","stream":true,"input":[` +
		`{"type":"additional_tools","id":"` + testCodexAdditionalToolsUUIDID + `","role":"developer","tools":[{"type":"function","name":"lookup","parameters":{"type":"object"}}]},` +
		`{"type":"item_reference","id":"` + testCodexAdditionalToolsUUIDID + `"},` +
		`{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)

	for _, tc := range []struct {
		name    string
		account *domain.Account
	}{
		{"oauth", &domain.Account{ID: 101, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Concurrency: 1, Credentials: map[string]any{"access_token": "test-token", "chatgpt_account_id": "acct-test"}}},
		{"apikey", &domain.Account{ID: 102, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Concurrency: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sse := strings.Join([]string{
				`data: {"type":"response.completed","response":{"id":"resp_ids","model":"gpt-5.5","status":"completed","usage":{"input_tokens":1,"output_tokens":1}}}`,
				``,
			}, "\n")
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sse)),
			}}
			svc := &OpenAIGatewayService{
				cfg:          &config.Config{Gateway: config.GatewayConfig{MaxLineSize: 1 << 20}},
				httpUpstream: upstream,
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)

			_, err := svc.proxyOpenAIWSHTTPBridgeTurn(
				context.Background(), c, tc.account, "test-token", payload, len(payload),
				"gpt-5.5", "", "", "", "", 1,
				func([]byte) error { return nil },
			)
			require.NoError(t, err)
			require.NotEmpty(t, upstream.LastBody)
			if tc.account.Type == domain.AccountTypeOAuth {
				require.Equal(t, testCodexAdditionalToolsCompactID, gjson.GetBytes(upstream.LastBody, `input.#(type=="additional_tools").id`).String())
				require.Equal(t, testCodexAdditionalToolsCompactID, gjson.GetBytes(upstream.LastBody, `input.#(type=="item_reference").id`).String())
			} else {
				require.NotContains(t, string(upstream.LastBody), testCodexAdditionalToolsCompactID)
			}
		})
	}
}
