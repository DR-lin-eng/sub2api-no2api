//go:build unit

package gateway

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestVideoBridgeTaskLifecycle(t *testing.T) {
	const arkPath = "/api/v3/contents/generations/tasks"
	const videosPath = "/v1/videos"
	const model = "doubao-seedance-2-6-261215"
	for _, tc := range []struct {
		name, clientPath, upstreamPath, protocol, tag string
	}{
		{"ark to third party", arkPath, videosPath, mediaprotocol.ThirdPartyVideo, "s2m1.third_party_video."},
		{"videos to ark", videosPath, arkPath, mediaprotocol.ArkProtocol, "s2m1.ark_videos."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := fixtureVideoProvider()
			account.Credentials["base_url"] = "https://upstream.example"
			account.Credentials["media_protocol"] = tc.protocol
			account.Credentials["model_mapping"] = map[string]any{"movie": model}
			repo := newReproVideoBillingRepo()
			hold := reproExpiredHold(repo, "bridge", 2)
			hold.Model = "movie"
			group := &domain.Group{ID: hold.GroupID, Platform: domain.PlatformMultimodal}
			key := &domain.APIKey{ID: hold.APIKeyID, UserID: hold.UserID, GroupID: &group.ID, Group: group}
			posts, polls, downloads := 0, 0, 0
			statusBody := `{"id":"task1","status":"queued"}`
			port := videoProviderHTTP{serve: func(req *http.Request) (*http.Response, error) {
				if req.URL.Host == "cdn.example" {
					require.True(t, accounttransport.HTTPUpstreamPublicDestination(req.Context()))
					require.Equal(t, appbilling.BalanceHoldStatusSettled, hold.Status)
					require.Empty(t, req.Header.Get("Authorization"))
					require.Empty(t, req.Header.Get("Cookie"))
					require.Equal(t, "bytes=0-3", req.Header.Get("Range"))
					downloads++
					r := videoHTTPResponse(206, "video/mp4", "clip")
					r.Header.Set("Content-Range", "bytes 0-3/100")
					return r, nil
				}
				require.Equal(t, "Bearer provider-secret", req.Header.Get("Authorization"))
				if req.Method == http.MethodPost {
					posts++
					require.Equal(t, tc.upstreamPath, req.URL.Path)
					b, err := io.ReadAll(req.Body)
					require.NoError(t, err)
					wire := gjson.ParseBytes(b)
					require.Equal(t, model, wire.Get("model").Str)
					if tc.protocol == mediaprotocol.ArkProtocol {
						require.False(t, wire.Get("client_request_id").Exists())
						require.Equal(t, "waves", wire.Get("content.0.text").Str)
						require.Equal(t, "9:16", wire.Get("ratio").Str)
						require.Equal(t, int64(8), wire.Get("duration").Int())
						return videoHTTPResponse(200, "application/json", `{"id":"task1","status":"succeeded","content":{"video_url":"https://cdn.example/secret"}}`), nil
					}
					require.NotEmpty(t, wire.Get("client_request_id").Str)
					require.Equal(t, "waves", wire.Get("prompt").Str)
					require.Equal(t, "720p", wire.Get("resolution").Str)
					require.False(t, wire.Get("size").Exists())
					require.Equal(t, "8", wire.Get("seconds").Str)
					return videoHTTPResponse(200, "application/json", `{"task_id":"task1","video_url":"https://cdn.example/secret"}`), nil
				}
				require.Equal(t, http.MethodGet, req.Method)
				require.Equal(t, tc.upstreamPath+"/task1", req.URL.Path)
				require.Empty(t, req.Header.Get("Range"))
				polls++
				return videoHTTPResponse(200, "application/json", statusBody), nil
			}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, cache: &reproGatewayCache{}, usageBillingRepo: repo, httpUpstream: port}
			call := func(op mediaprotocol.Operation, path, id string, body []byte, reservation *domain.BalanceHoldRecord) (*httptest.ResponseRecorder, *domain.OpenAIForwardResult, error) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				method := http.MethodGet
				if op == mediaprotocol.VideoGenerate {
					method = http.MethodPost
				}
				if op == mediaprotocol.VideoCancel {
					method = http.MethodDelete
				}
				c.Request = httptest.NewRequest(method, path, bytes.NewReader(body))
				c.Set("api_key", key)
				c.Request.Header.Set("Cookie", "fixture")
				if op == mediaprotocol.VideoContent {
					c.Request.Header.Set("Range", "bytes=0-3")
				}
				if strings.HasPrefix(path, arkPath) {
					MarkMultimodalArkNativeTask(c)
				} else if op == mediaprotocol.VideoGenerate {
					c.Set(MultimodalVideosClientKey, true)
				}
				result, err := svc.ForwardMultimodalMedia(t.Context(), c, account, op, id, body, "application/json", reservation)
				require.Empty(t, w.Header().Get("Location"))
				require.NotContains(t, w.Body.String(), "secret")
				require.NotContains(t, w.Body.String(), "cdn.example")
				return w, result, err
			}
			body := []byte(`{"model":"movie","prompt":"waves","duration":8,"resolution":"720p","aspect_ratio":"9:16"}`)
			w, result, err := call(mediaprotocol.VideoGenerate, tc.clientPath, "", body, hold)
			require.NoError(t, err)
			id := result.ResponseID
			require.True(t, strings.HasPrefix(id, tc.tag), id)
			require.Equal(t, id, hold.UpstreamRequestID)
			require.Equal(t, "movie", result.BillingModel)
			require.Equal(t, tc.protocol == mediaprotocol.ThirdPartyVideo, result.ThirdPartyVideo)
			if tc.clientPath == arkPath {
				require.JSONEq(t, `{"id":"`+id+`"}`, w.Body.String())
			} else {
				require.Equal(t, "queued", gjson.Get(w.Body.String(), "status").Str)
				require.False(t, gjson.Get(w.Body.String(), "url").Exists())
			}
			// Recreate the gateway with no cached binding and a changed account
			// protocol. The original route and download mode follow the saved ID.
			svc = &OpenAIGatewayService{cfg: &config.Config{}, usageBillingRepo: repo, httpUpstream: port}
			account.Credentials["media_protocol"] = "relay"
			owner, err := svc.ResolveMultimodalVideoTaskOwner(t.Context(), key, id)
			require.NoError(t, err)
			require.Equal(t, account.ID, owner)
			arkStatus, videosStatus := arkPath+"/"+id, videosPath+"/"+id
			w, _, err = call(mediaprotocol.VideoStatus, arkStatus, id, nil, nil)
			require.NoError(t, err)
			require.Equal(t, "queued", gjson.Get(w.Body.String(), "status").Str)
			require.False(t, gjson.Get(w.Body.String(), "content").Exists())
			if tc.protocol == mediaprotocol.ThirdPartyVideo {
				_, _, err = call(mediaprotocol.VideoCancel, arkStatus, id, nil, nil)
				require.ErrorIs(t, err, mediaprotocol.ErrUnsupported)
				require.Equal(t, 1, polls)
				statusBody = `{"id":"task1","status":"completed"}`
			} else {
				statusBody = `{"id":"task1","status":"succeeded","content":{}}`
			}
			w, _, err = call(mediaprotocol.VideoStatus, arkStatus, id, nil, nil)
			require.NoError(t, err)
			require.Equal(t, "running", gjson.Get(w.Body.String(), "status").Str)
			require.False(t, gjson.Get(w.Body.String(), "content").Exists())
			w, _, err = call(mediaprotocol.VideoContent, videosStatus+"/content", id, nil, nil)
			require.NoError(t, err)
			require.Equal(t, 409, w.Code)
			require.Empty(t, repo.releaseCalls)
			require.Empty(t, repo.captureCalls)
			require.Zero(t, downloads)
			if tc.protocol == mediaprotocol.ThirdPartyVideo {
				statusBody = `{"id":"task1","status":"completed","video_url":"https://cdn.example/secret","usage":{"completion_tokens":123}}`
			} else {
				statusBody = `{"id":"task1","model":"hidden","status":"succeeded","content":{"video_url":"https://cdn.example/secret"},"usage":{"completion_tokens":123}}`
			}
			repo.captureErr = errors.New("billing temporarily unavailable")
			w, _, err = call(mediaprotocol.VideoStatus, arkStatus, id, nil, nil)
			require.ErrorIs(t, err, appbilling.ErrBalanceHoldFailed)
			require.Empty(t, w.Body.String())
			require.Equal(t, appbilling.BalanceHoldStatusPending, hold.Status)
			repo.captureErr = nil
			w, _, err = call(mediaprotocol.VideoStatus, arkStatus, id, nil, nil)
			require.NoError(t, err)
			status := gjson.Parse(w.Body.String())
			require.Equal(t, "succeeded", status.Get("status").Str)
			require.Equal(t, id, status.Get("id").Str)
			require.Equal(t, "movie", status.Get("model").Str)
			require.Equal(t, hold.CreatedAt.Unix(), status.Get("created_at").Int())
			require.Equal(t, int64(8), status.Get("duration").Int())
			require.Equal(t, "720p", status.Get("resolution").Str)
			require.Equal(t, videosStatus+"/content", status.Get("content.video_url").Str)
			require.Equal(t, int64(123), status.Get("usage.completion_tokens").Int())
			w, _, err = call(mediaprotocol.VideoStatus, videosStatus, id, nil, nil)
			require.NoError(t, err)
			require.Equal(t, "completed", gjson.Get(w.Body.String(), "status").Str)
			for _, field := range []string{"url", "video_url", "result_url", "metadata.url"} {
				require.Equal(t, videosStatus+"/content", gjson.Get(w.Body.String(), field).Str)
			}
			w, _, err = call(mediaprotocol.VideoContent, videosStatus+"/content?response_format=url", id, nil, nil)
			require.NoError(t, err)
			require.Equal(t, 206, w.Code)
			require.Equal(t, "clip", w.Body.String())
			require.Equal(t, 1, downloads)
			require.Equal(t, 1, posts)
			require.Len(t, repo.captureCalls, 2, "one failed capture, one successful retry")
			require.Empty(t, repo.releaseCalls)
		})
	}
}

func TestVideoBridgeNoReplayOnUnknownArkSubmission(t *testing.T) {
	account := fixtureVideoProvider()
	account.Credentials["media_protocol"] = "ark"
	account.Credentials["model_mapping"] = map[string]any{"movie": "doubao-seedance-2-6-261215"}
	for _, code := range []int{200, 408, 502} {
		calls := 0
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: videoProviderHTTP{serve: func(req *http.Request) (*http.Response, error) {
			calls++
			require.Equal(t, http.MethodPost, req.Method)
			return videoHTTPResponse(code, "application/json", `{"message":"no acknowledgement"}`), nil
		}}}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/v1/videos", nil)
		c.Set(MultimodalVideosClientKey, true)
		body := []byte(`{"model":"movie","prompt":"waves","duration":8,"resolution":"720p"}`)
		_, err := svc.ForwardMultimodalMedia(t.Context(), c, account, mediaprotocol.VideoGenerate, "", body, "application/json", nil)
		require.ErrorContains(t, err, "outcome unknown")
		var retry *domain.UpstreamFailoverError
		require.False(t, errors.As(err, &retry))
		require.Equal(t, 1, calls)
		require.Empty(t, w.Body.String())
	}
}
