//go:build unit

package gateway

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestForwardGrokMessagesReplayedThinkingSignatureRetryDropsEmptyReasoning(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := []byte(`{
		"model":"grok-4.7","max_tokens":64,"stream":true,
		"messages":[
			{"role":"user","content":"hi"},
			{"role":"assistant","content":[
				{"type":"thinking","thinking":"step","signature":"enc-grok-sig-1"},
				{"type":"text","text":"hello"}
			]},
			{"role":"user","content":"again"}
		]
	}`)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
	c.Set("api_key", &domain.APIKey{ID: 9523})

	account := healthyGrokOAuthGatewayTestAccount(803, "access-token")
	repo := &testutil.GrokQuotaAccountRepo{MockAccountRepoForPlatform: &testutil.MockAccountRepoForPlatform{
		AccountsByID: map[int64]*domain.Account{account.ID: account},
	}}
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"code":"invalid-argument","error":"Could not decrypt the provided encrypted_content."}`)),
		},
		grokMessagesSSECompletedResponse("resp_messages_retry_recovered", 0),
	}}
	svc := &OpenAIGatewayService{
		httpUpstream:      upstream,
		grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, nil)),
		accountRepo:       repo,
	}

	result, err := svc.ForwardAsAnthropic(context.Background(), c, account, body, "", "")
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.Bodies, 2)

	firstReasoning := gjson.GetBytes(upstream.Bodies[0], `input.#(type=="reasoning")`)
	require.True(t, firstReasoning.Exists())
	require.Equal(t, "enc-grok-sig-1", firstReasoning.Get("encrypted_content").String())
	require.JSONEq(t, `[]`, firstReasoning.Get("summary").Raw)

	require.False(t, gjson.GetBytes(upstream.Bodies[1], `input.#(type=="reasoning")`).Exists(),
		"retry body must drop empty reasoning shell after stripping encrypted_content: %s", string(upstream.Bodies[1]))
	require.Equal(t, int64(3), gjson.GetBytes(upstream.Bodies[1], "input.#").Int())
}

func TestTrimGrokInvalidEncryptedContentRetryBodyDropsEmptySummaryReasoning(t *testing.T) {
	body := []byte(`{"model":"grok-4.7","input":[
		{"type":"reasoning","id":"rs_empty","encrypted_content":"enc-empty"},
		{"type":"reasoning","id":"rs_empty_content","encrypted_content":"enc-empty-content","content":[]},
		{"type":"reasoning","id":"rs_summary","encrypted_content":"enc-keep","summary":[{"type":"summary_text","text":"visible"}]},
		{"type":"reasoning","id":"rs_content","encrypted_content":"enc-content","content":"visible content"},
		{"type":"message","role":"user","content":"continue"}
	]}`)

	patched, err := gatewayprotocol.PatchGrokResponsesBody(body, "grok-4.7")
	require.NoError(t, err)
	require.JSONEq(t, `[]`, gjson.GetBytes(patched, "input.0.summary").Raw)

	retry, changed, err := prepareGrokReplayRetry(patched, false)
	require.NoError(t, err)
	require.True(t, changed)

	items := gjson.GetBytes(retry, "input").Array()
	require.Len(t, items, 3)
	require.Equal(t, "rs_summary", items[0].Get("id").String())
	require.False(t, items[0].Get("encrypted_content").Exists())
	require.Equal(t, "visible", items[0].Get("summary.0.text").String())
	require.Equal(t, "rs_content", items[1].Get("id").String())
	require.False(t, items[1].Get("encrypted_content").Exists())
	require.Equal(t, "visible content", items[1].Get("content").String())
	require.JSONEq(t, `[]`, items[1].Get("summary").Raw)
	require.Equal(t, "message", items[2].Get("type").String())

	// Single-object input containing only an empty reasoning item deletes input cleanly.
	singleObj := []byte(`{"model":"grok-4.7","input":{"type":"reasoning","encrypted_content":"enc-only","summary":[]}}`)
	retrySingle, changedSingle, err := prepareGrokReplayRetry(singleObj, false)
	require.NoError(t, err)
	require.True(t, changedSingle)
	require.False(t, gjson.GetBytes(retrySingle, "input").Exists())
}

func TestGrokCompactionReplay422PreservesVisibleSummary(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	body := []byte(`{"model":"grok-4.7","metadata":{"id":9007199254740993},"input":[{"type":"compaction","encrypted_content":"enc","summary":[{"type":"summary_text","text":"visible"}]},{"type":"message","role":"user","content":"continue"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
	a := &domain.Account{ID: 9523, Platform: domain.PlatformGrok, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://api.x.ai/v1"}}
	u := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		{StatusCode: 422, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"Could not decode the compaction blob"}}`))},
		{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"resp_recovered","model":"grok-4.7","status":"completed","output":[],"usage":{"input_tokens":5,"output_tokens":1}}`))},
	}}
	svc := &OpenAIGatewayService{httpUpstream: u}
	res, err := svc.forwardGrokResponses(t.Context(), c, a, body, "grok-4.7", false, time.Now())
	require.NoError(t, err)
	require.Equal(t, 5, res.Usage.InputTokens)
	require.Len(t, u.Bodies, 2)
	require.Equal(t, "enc", gjson.GetBytes(u.Bodies[0], "input.0.encrypted_content").Str)
	require.False(t, gjson.GetBytes(u.Bodies[1], `input.#(type=="reasoning")`).Exists())
	require.Contains(t, gjson.GetBytes(u.Bodies[1], "input.0.content.0.text").Str, "visible")
	require.Equal(t, "9007199254740993", gjson.GetBytes(u.Bodies[1], "metadata.id").Raw)
	require.Equal(t, u.Requests[0].Header.Get("Authorization"), u.Requests[1].Header.Get("Authorization"))
	require.False(t, isGrokInvalidEncryptedContentResponse(422, []byte(`{"detail":"Cannot decode unrelated field"}`)))
	require.False(t, isGrokInvalidEncryptedContentResponse(400, []byte(`{"code":"invalid_compaction","usage":{"input_tokens":4}}`)))
}
