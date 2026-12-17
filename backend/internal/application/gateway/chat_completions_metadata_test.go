//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	chatMetaSessionID   = "3f0c9a52-7b1e-4d6a-9c38-5e2f0a1b7c44"
	chatMetaJSONUserID  = `{"device_id":"device-1","session_id":"` + chatMetaSessionID + `"}`
	chatMetaLegacyUser  = "user_a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2_account__session_" + chatMetaSessionID
	chatMetaConverted   = `{"model":"claude-sonnet-4-5","max_tokens":64,"messages":[{"role":"user","content":"hi"}],"stream":true}`
	chatMetaChatPrefix  = `{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}],`
	chatMetaNoMetaChat  = `{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}]}`
	chatMetaOnlyUserKey = `{"user_id":`
)

func chatMetaQuote(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	require.NoError(t, err)
	return string(b)
}

func TestWithChatCompletionsMetadataUserID_Carries(t *testing.T) {
	for name, userID := range map[string]string{"json": chatMetaJSONUserID, "legacy": chatMetaLegacyUser} {
		t.Run(name, func(t *testing.T) {
			quoted := chatMetaQuote(t, userID)
			chat := []byte(chatMetaChatPrefix + `"metadata":{"user_id":` + quoted + `}}`)
			out := withChatCompletionsMetadataUserID(chat, []byte(chatMetaConverted))

			require.Equal(t, chatMetaOnlyUserKey+quoted+`}`, gjson.GetBytes(out, "metadata").Raw)
			require.Equal(t, userID, gjson.GetBytes(out, "metadata.user_id").String())
			rest, err := sjson.DeleteBytes(out, "metadata")
			require.NoError(t, err)
			require.Equal(t, chatMetaConverted, string(rest), "everything but metadata is unchanged")
		})
	}
}

func TestWithChatCompletionsMetadataUserID_KeepsEscapesAndOtherKeysOut(t *testing.T) {
	// The id is carried as the client's own string token, escapes included.
	userID := `{"device_id":"dév","session_id":"` + chatMetaSessionID + `"}`
	chat := []byte(chatMetaChatPrefix + `"metadata":{"trace":"x","user_id":"{\"device_id\":\"dév\",\"session_id\":\"` + chatMetaSessionID + `\"}","other":{"a":1}}}`)
	out := withChatCompletionsMetadataUserID(chat, []byte(chatMetaConverted))
	require.Equal(t, `{"user_id":"{\"device_id\":\"dév\",\"session_id\":\"`+chatMetaSessionID+`\"}"}`, gjson.GetBytes(out, "metadata").Raw)
	require.Equal(t, userID, gjson.GetBytes(out, "metadata.user_id").String())
	require.False(t, gjson.GetBytes(out, "metadata.trace").Exists())
	require.False(t, gjson.GetBytes(out, "metadata.other").Exists())
}

func TestWithChatCompletionsMetadataUserID_LeavesBodyAlone(t *testing.T) {
	cases := map[string]string{
		"no metadata":             chatMetaNoMetaChat,
		"metadata string":         chatMetaChatPrefix + `"metadata":"x"}`,
		"metadata array":          chatMetaChatPrefix + `"metadata":[{"user_id":` + chatMetaQuote(t, chatMetaJSONUserID) + `}]}`,
		"metadata null":           chatMetaChatPrefix + `"metadata":null}`,
		"metadata without id":     chatMetaChatPrefix + `"metadata":{"trace":"x"}}`,
		"user_id number":          chatMetaChatPrefix + `"metadata":{"user_id":12345}}`,
		"user_id object":          chatMetaChatPrefix + `"metadata":{"user_id":` + chatMetaJSONUserID + `}}`,
		"user_id array":           chatMetaChatPrefix + `"metadata":{"user_id":[` + chatMetaQuote(t, chatMetaJSONUserID) + `]}}`,
		"user_id null":            chatMetaChatPrefix + `"metadata":{"user_id":null}}`,
		"user_id empty":           chatMetaChatPrefix + `"metadata":{"user_id":""}}`,
		"user_id bare uuid":       chatMetaChatPrefix + `"metadata":{"user_id":"` + chatMetaSessionID + `"}}`,
		"user_id free text":       chatMetaChatPrefix + `"metadata":{"user_id":"alice"}}`,
		"json without device_id":  chatMetaChatPrefix + `"metadata":{"user_id":` + chatMetaQuote(t, `{"session_id":"`+chatMetaSessionID+`"}`) + `}}`,
		"json empty device_id":    chatMetaChatPrefix + `"metadata":{"user_id":` + chatMetaQuote(t, `{"device_id":"","session_id":"`+chatMetaSessionID+`"}`) + `}}`,
		"json without session_id": chatMetaChatPrefix + `"metadata":{"user_id":` + chatMetaQuote(t, `{"device_id":"device-1"}`) + `}}`,
		"json empty session_id":   chatMetaChatPrefix + `"metadata":{"user_id":` + chatMetaQuote(t, `{"device_id":"device-1","session_id":""}`) + `}}`,
		"json malformed":          chatMetaChatPrefix + `"metadata":{"user_id":"{\"device_id\":"}}`,
		"legacy short session":    chatMetaChatPrefix + `"metadata":{"user_id":"user_a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2_account__session_123"}}`,
		"top-level user only":     chatMetaChatPrefix + `"user":` + chatMetaQuote(t, chatMetaJSONUserID) + `}`,
	}
	for name, chat := range cases {
		t.Run(name, func(t *testing.T) {
			out := withChatCompletionsMetadataUserID([]byte(chat), []byte(chatMetaConverted))
			require.Equal(t, chatMetaConverted, string(out))
			require.False(t, gjson.GetBytes(out, "metadata").Exists())
		})
	}
}

func chatMetaStreamUpstream() *testutil.HttpUpstreamRecorder {
	return &testutil.HttpUpstreamRecorder{Resp: nativeAnthropicStreamResponse()}
}

func chatMetaRequestBody(userID string) []byte {
	return []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}],"stream":true,` +
		`"metadata":{"trace":"x","user_id":` + userID + `}}`)
}

func chatMetaContext(body []byte) *gin.Context {

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(string(body)))
	c.Request.Header.Set("Content-Type", "application/json")
	return c
}

// The Anthropic-platform path (GatewayService.ForwardAsChatCompletions).
func TestForwardAsChatCompletions_CarriesMetadataUserID(t *testing.T) {
	for name, tc := range map[string]struct {
		userID string
		want   bool
	}{
		"json":    {chatMetaQuote(t, chatMetaJSONUserID), true},
		"legacy":  {chatMetaQuote(t, chatMetaLegacyUser), true},
		"bare id": {chatMetaQuote(t, chatMetaSessionID), false},
		"number":  {`12345`, false},
	} {
		t.Run(name, func(t *testing.T) {
			body := chatMetaRequestBody(tc.userID)
			upstream := chatMetaStreamUpstream()
			svc := &GatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			account := &domain.Account{ID: 1, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk-test"}}
			_, err := svc.ForwardAsChatCompletions(context.Background(), chatMetaContext(body), account, body, nil)
			require.NoError(t, err)
			require.NotEmpty(t, upstream.LastBody)
			if !tc.want {
				require.False(t, gjson.GetBytes(upstream.LastBody, "metadata").Exists(), string(upstream.LastBody))
				return
			}
			require.Equal(t, `{"user_id":`+tc.userID+`}`, gjson.GetBytes(upstream.LastBody, "metadata").Raw, string(upstream.LastBody))
		})
	}
}

// OAuth accounts keep the id the mimicry synthesizes: the client's id is not carried.
func TestForwardAsChatCompletions_OAuthAccountKeepsSynthesizedMetadataUserID(t *testing.T) {
	forward := func(t *testing.T, body []byte) []byte {
		t.Helper()
		upstream := chatMetaStreamUpstream()
		svc := &GatewayService{
			cfg:          rawChatCompletionsTestConfig(),
			httpUpstream: upstream,
			identityService: nilcontract.Normalize[GatewayAccountIdentity](clientidentity.NewIdentityService(&stubIdentityCache{fingerprint: &domain.Fingerprint{
				UserAgent: "claude-cli/2.9.0 (external, cli)", ClientID: "test-client", UpdatedAt: time.Now().Unix(),
			}})),
		}
		account := &domain.Account{ID: 1, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "tok"}}
		_, err := svc.ForwardAsChatCompletions(context.Background(), chatMetaContext(body), account, body, nil)
		require.NoError(t, err)
		require.NotEmpty(t, upstream.LastBody)
		return upstream.LastBody
	}

	withID := forward(t, chatMetaRequestBody(chatMetaQuote(t, chatMetaJSONUserID)))
	withoutID := forward(t, []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}],"stream":true,"metadata":{"trace":"x"}}`))

	require.NotEmpty(t, gjson.GetBytes(withoutID, "metadata.user_id").String(), string(withoutID))
	require.Equal(t, gjson.GetBytes(withoutID, "metadata").Raw, gjson.GetBytes(withID, "metadata").Raw, string(withID))
	require.NotContains(t, string(withID), "device-1")
}

// The native Anthropic endpoint path (OpenAIGatewayService.forwardChatCompletionsViaNativeAnthropic).
func TestForwardChatCompletionsViaNativeAnthropic_CarriesMetadataUserID(t *testing.T) {
	for name, tc := range map[string]struct {
		userID string
		want   bool
	}{
		"json":    {chatMetaQuote(t, chatMetaJSONUserID), true},
		"legacy":  {chatMetaQuote(t, chatMetaLegacyUser), true},
		"bare id": {chatMetaQuote(t, chatMetaSessionID), false},
		"number":  {`12345`, false},
	} {
		t.Run(name, func(t *testing.T) {
			body := chatMetaRequestBody(tc.userID)
			upstream := chatMetaStreamUpstream()
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			_, err := svc.forwardChatCompletionsViaNativeAnthropic(context.Background(), chatMetaContext(body), nativeAnthropicTestAccount(), body, "")
			require.NoError(t, err)
			require.NotEmpty(t, upstream.LastBody)
			if !tc.want {
				require.False(t, gjson.GetBytes(upstream.LastBody, "metadata").Exists(), string(upstream.LastBody))
				return
			}
			require.Equal(t, `{"user_id":`+tc.userID+`}`, gjson.GetBytes(upstream.LastBody, "metadata").Raw, string(upstream.LastBody))
		})
	}
}

func nativeAnthropicStreamResponse() *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(
		`event: message_start
data: {"type":"message_start","message":{"id":"msg_meta","type":"message","role":"assistant","model":"claude-sonnet-4-5","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}

event: message_stop
data: {"type":"message_stop"}

`))}
}

func nativeAnthropicTestAccount() *domain.Account {
	account := rawChatCompletionsTestAccount()
	account.Platform = domain.PlatformKimi
	account.Credentials["api_protocol"] = domain.APIProtocolAnthropic
	account.Credentials["api_base_urls"] = map[string]any{"anthropic": "https://api.example.com"}
	return account
}

func TestForwardAsChatCompletions_SessionHeaderFallback(t *testing.T) {
	forward := func(keyID int64, conversation, claudeSession string, body []byte) string {
		t.Helper()
		c := chatMetaContext(body)
		c.Set("api_key", &domain.APIKey{ID: keyID})
		c.Request.Header.Set("X-Conversation-ID", conversation)
		c.Request.Header.Set("X-Claude-Code-Session-Id", claudeSession)
		c.Request.Header.Set("X-Conversation-Request-ID", "request-only")
		upstream := chatMetaStreamUpstream()
		svc := &GatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
		account := &domain.Account{ID: 1, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk-test"}}
		_, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, nil)
		require.NoError(t, err)
		return gjson.GetBytes(upstream.LastBody, "metadata.user_id").String()
	}

	body := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}],"stream":true}`)
	first := forward(1, "conversation-a", "", body)
	require.Equal(t, first, forward(1, "conversation-a", "", body))
	require.NotContains(t, first, "conversation-a")
	parsed := clientidentity.ParseMetadataUserID(first)
	require.NotNil(t, parsed)
	require.True(t, parsed.IsNewFormat)

	next := clientidentity.ParseMetadataUserID(forward(1, "conversation-b", "", body))
	require.NotNil(t, next)
	require.Equal(t, parsed.DeviceID, next.DeviceID)
	require.NotEqual(t, parsed.SessionID, next.SessionID)
	other := clientidentity.ParseMetadataUserID(forward(2, "conversation-a", "", body))
	require.NotNil(t, other)
	require.NotEqual(t, parsed.DeviceID, other.DeviceID)
	require.NotEqual(t, parsed.SessionID, other.SessionID)

	require.Empty(t, forward(0, "conversation-a", "", body))
	require.Empty(t, forward(1, "", "", body))
	require.Empty(t, forward(1, "conversation-a", chatMetaSessionID, body))
	client := chatMetaRequestBody(chatMetaQuote(t, chatMetaJSONUserID))
	require.Equal(t, chatMetaJSONUserID, forward(1, "conversation-a", "", client))
}
