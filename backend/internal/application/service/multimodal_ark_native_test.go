//go:build unit

package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestArkNativeVideoTaskThroughMultimodalOwner(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const rawID = "cgt-native1"
	var status atomic.Value
	status.Store("running")
	var wireBody atomic.Value
	var requests atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		data, _ := io.ReadAll(r.Body)
		wireBody.Store(string(data))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations/tasks":
			fmt.Fprintf(w, `{"id":%q}`, rawID)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/contents/generations/tasks/"+rawID:
			fmt.Fprintf(w, `{"id":%q,"model":"seedance-up","status":%q,"duration":5,"resolution":"720p","content":{"video_url":"https://cdn.example/out.mp4"},"usage":{"completion_tokens":108900}}`, rawID, status.Load())
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(up.Close)
	account := &Account{ID: 99, Platform: PlatformMultimodal, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"base_url": up.URL + "/api/v3", "api_key": "fixture-key", "media_protocol": "ark",
			"model_mapping": map[string]any{"my-video": "seedance-up"}}}
	repo := newReproVideoBillingRepo()
	svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: &config.Config{}, cache: &reproGatewayCache{}, usageBillingRepo: repo, httpUpstream: mediaProtocolHTTP{client: up.Client()}})
	group := Group{ID: 3, Platform: PlatformMultimodal}
	key := &APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: &group}
	call := func(op MultimodalMediaEndpoint, id string, body []byte, hold *BalanceHoldRecord) (*httptest.ResponseRecorder, *OpenAIForwardResult, error) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v3/contents/generations/tasks", bytes.NewReader(body))
		c.Set("api_key", key)
		gatewaycore.MarkMultimodalArkNativeTask(c)
		result, err := svc.ForwardMultimodalMedia(context.Background(), c, account, op, id, body, "application/json", hold)
		return w, result, err
	}

	native := []byte(`{"model":"my-video","content":[{"type":"text","text":"waves"},{"type":"image_url","image_url":{"url":"https://ref.example/a.jpg"},"role":"first_frame"}],"duration":5,"resolution":"720p","ratio":"16:9","generate_audio":true}`)
	body, err := gatewaycore.NormalizeArkNativeVideoTaskRequest(native)
	require.NoError(t, err)
	require.Equal(t, "waves", gjson.GetBytes(body, "prompt").String())
	info := grokupstream.ParseGrokMediaRequest("application/json", body)
	require.Equal(t, 5, info.DurationSeconds)
	require.Equal(t, VideoBillingResolution720P, info.Resolution)

	hold := reproExpiredHold(repo, "ark-native", 1)
	w, result, err := call(mediaprotocol.VideoGenerate, "", body, hold)
	require.NoError(t, err)
	sent := wireBody.Load().(string)
	require.Equal(t, "seedance-up", gjson.Get(sent, "model").String())
	require.Equal(t, "first_frame", gjson.Get(sent, "content.1.role").String())
	require.True(t, gjson.Get(sent, "generate_audio").Bool())
	require.Equal(t, int64(5), gjson.Get(sent, "duration").Int())
	require.False(t, gjson.Get(sent, "prompt").Exists())
	id := result.ResponseID
	require.NotEqual(t, rawID, id)
	require.Equal(t, id, hold.UpstreamRequestID)
	require.JSONEq(t, fmt.Sprintf(`{"id":%q}`, id), w.Body.String())

	w, _, err = call(mediaprotocol.VideoStatus, id, nil, nil)
	require.NoError(t, err)
	require.Equal(t, id, gjson.Get(w.Body.String(), "id").String())
	require.Equal(t, "running", gjson.Get(w.Body.String(), "status").String())
	require.Empty(t, repo.captureCalls)

	status.Store("succeeded")
	w, _, err = call(mediaprotocol.VideoStatus, id, nil, nil)
	require.NoError(t, err)
	require.Equal(t, "succeeded", gjson.Get(w.Body.String(), "status").String())
	require.Equal(t, "https://cdn.example/out.mp4", gjson.Get(w.Body.String(), "content.video_url").String())
	require.NotContains(t, w.Body.String(), `"id":"`+rawID+`"`)
	require.Len(t, repo.captureCalls, 1)
	// Repeated reads never settle again.
	_, _, err = call(mediaprotocol.VideoStatus, id, nil, nil)
	require.NoError(t, err)
	require.Len(t, repo.captureCalls, 1)

	// A settlement failure withholds the native result URL.
	delete(repo.holds, hold.HoldKey)
	failing := reproExpiredHold(repo, "ark-native-capture", 1)
	_, result, err = call(mediaprotocol.VideoGenerate, "", body, failing)
	require.NoError(t, err)
	repo.captureErr = fmt.Errorf("fixture ledger unavailable")
	w, _, err = call(mediaprotocol.VideoStatus, result.ResponseID, nil, nil)
	require.Error(t, err)
	require.NotContains(t, w.Body.String(), "cdn.example")
	repo.captureErr = nil

	// Relay accounts cannot serve the native protocol; nothing reaches upstream.
	before := requests.Load()
	delete(account.Credentials, "media_protocol")
	_, _, err = call(mediaprotocol.VideoGenerate, "", body, nil)
	require.ErrorIs(t, err, mediaprotocol.ErrUnsupported)
	require.Equal(t, before, requests.Load())
}

func TestNormalizeArkNativeVideoTaskRequestRejectsUnsafeFields(t *testing.T) {
	for _, raw := range []string{
		`[]`,
		`{"model":"m","content":[{"type":"text","text":"x"}],"callback_url":"https://hook.example"}`,
		`{"model":"m","content":[{"type":"text","text":"x"}],"prompt":"other"}`,
		`{"model":"m","content":[{"type":"text","text":"x"}],"stream":true}`,
	} {
		_, err := gatewaycore.NormalizeArkNativeVideoTaskRequest([]byte(raw))
		require.Error(t, err, raw)
	}
}
