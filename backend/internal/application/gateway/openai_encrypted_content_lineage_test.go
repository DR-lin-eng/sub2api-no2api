package gateway

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const lineageFixture = `{"model":"gpt-5","stream":false,"input":[{"type":"reasoning","id":"rs_bad","encrypted_content":"bad","summary":[{"type":"summary_text","text":"keep bad summary"}]},{"type":"reasoning","id":"rs_good","encrypted_content":"good","summary":[]},{"type":"message","role":"user","content":[{"type":"input_text","text":"next","nonce":9007199254740993}]}]}`

func TestInvalidEncryptedLineageSelectsRejectedItem(t *testing.T) {
	digests, targeted := collectOpenAIEncryptedContentDigestsForErrorRaw([]byte(lineageFixture), "The encrypted content for item 'rs_bad' could not be verified.")
	require.True(t, targeted)
	require.Equal(t, []string{openAIEncryptedContentDigest("bad")}, digests)
	got, count, err := stripOpenAIInvalidEncryptedContentRaw([]byte(lineageFixture), openAIEncryptedDigestSet(digests))
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.False(t, gjson.GetBytes(got, "input.0.encrypted_content").Exists())
	require.Equal(t, "good", gjson.GetBytes(got, "input.1.encrypted_content").Str)
	require.Equal(t, "keep bad summary", gjson.GetBytes(got, "input.0.summary.0.text").Str)
	require.Equal(t, "9007199254740993", gjson.GetBytes(got, "input.2.content.0.nonce").Raw)
	all, targeted := collectOpenAIEncryptedContentDigestsForErrorRaw([]byte(lineageFixture), "generic invalid encryption")
	require.False(t, targeted)
	require.Len(t, all, 2)
}

func TestInvalidEncryptedLineageTrackerWaitsForSpecificFailure(t *testing.T) {
	service := &OpenAIGatewayService{}
	scope := openaiws.InvalidEncryptedScope{APIKeyID: 1, AccountID: 2, Session: "thread"}
	tracker := openAIInvalidEncryptedTurnTracker{service: service, scope: scope, payload: []byte(lineageFixture)}
	tracker.record("generic invalid encryption")
	require.Nil(t, service.invalidEncryptedLineage.Load())
	tracker.record("The encrypted content for item rs_bad could not be verified.")
	tracker.flush()
	other := scope
	other.Session = "another-thread"
	require.Equal(t, map[string]struct{}{openAIEncryptedContentDigest("bad"): {}}, service.invalidEncryptedLineage.Load().Get(other))
}

func TestInvalidEncryptedBridgeAttributesTrailingTerminal(t *testing.T) {
	service := &OpenAIGatewayService{}
	scope := openaiws.InvalidEncryptedScope{APIKeyID: 1, AccountID: 2, Session: "thread"}
	tracker := &openAIInvalidEncryptedTurnTracker{service: service, scope: scope, payload: []byte(lineageFixture)}
	tracker.record("generic invalid encryption")
	body := io.NopCloser(strings.NewReader("event: response.failed\ndata: " + `{"type":"response.failed","response":{"error":{"code":"invalid_encrypted_content","message":"The encrypted content for item rs_bad could not be verified."}}}` + "\n\n"))
	observeInvalidEncryptedTerminal(bufio.NewScanner(body), body, tracker)
	tracker.flush()
	other := scope
	other.Session = "other"
	require.Equal(t, map[string]struct{}{openAIEncryptedContentDigest("bad"): {}}, service.invalidEncryptedLineage.Load().Get(other))
}

func TestInvalidEncryptedHTTPRecoveryIsTargetedAndAccountScoped(t *testing.T) {
	response := func(status int, body string) *http.Response {
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
	}
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		response(400, `{"error":{"code":"invalid_encrypted_content","message":"The encrypted content for item rs_bad could not be verified."}}`),
		response(200, `{"id":"resp_1","usage":{"input_tokens":1,"output_tokens":2}}`),
		response(200, `{"id":"resp_2","usage":{"input_tokens":1,"output_tokens":2}}`),
		response(200, `{"id":"resp_3","usage":{"input_tokens":1,"output_tokens":2}}`),
	}}
	service := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &domain.Account{ID: 9, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Concurrency: 1, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://example.com"}, Extra: map[string]any{"use_responses_api": true}}
	call := func(keyID int64, session string) {
		t.Helper()
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Request.Header.Set("session-id", session)
		c.Set("api_key", &domain.APIKey{ID: keyID})
		SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
		_, err := service.Forward(context.Background(), c, account, []byte(lineageFixture))
		require.NoError(t, err)
	}
	call(1, "a")
	require.Len(t, upstream.Bodies, 2)
	require.False(t, gjson.GetBytes(upstream.Bodies[1], "input.0.encrypted_content").Exists())
	require.Equal(t, "good", gjson.GetBytes(upstream.Bodies[1], "input.1.encrypted_content").Str)
	call(1, "b")
	require.False(t, gjson.GetBytes(upstream.Bodies[2], "input.0.encrypted_content").Exists())
	call(2, "a")
	require.Equal(t, "bad", gjson.GetBytes(upstream.Bodies[3], "input.0.encrypted_content").Str)
}
