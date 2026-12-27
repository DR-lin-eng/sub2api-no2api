//go:build unit

package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestVideoBridgeRoutePriorityAndFallback(t *testing.T) {
	const (
		arkPath    = "/api/v3/contents/generations/tasks"
		videosPath = "/v1/videos"
		arkBody    = `{"model":"movie","content":[{"type":"text","text":"pan"}],"duration":6,"ratio":"9:16","resolution":"720p"}`
		videosBody = `{"model":"movie","prompt":"pan","seconds":"6","size":"720x1280"}`
		mapped     = "doubao-seedance-2-6-261215"
	)
	account := func(id int64, protocol string) domain.Account {
		return domain.Account{
			ID: id, Type: domain.AccountTypeAPIKey, Platform: domain.PlatformMultimodal, Status: domain.StatusActive,
			Schedulable: true, GroupIDs: []int64{7100}, Concurrency: 4, Priority: int(id),
			Credentials: map[string]any{"media_protocol": protocol, "api_key": "mock", "base_url": "https://media.example",
				"model_mapping": map[string]any{"movie": mapped}},
		}
	}
	ark, third, relay := account(20, "ark"), account(10, mediaprotocol.ThirdPartyVideo), account(1, "relay")
	for _, tc := range []struct {
		name, path, body string
		accounts         []domain.Account
		want             int64
		limited          bool
	}{
		{"ark preferred", arkPath, arkBody, []domain.Account{relay, third, ark}, ark.ID, false},
		{"videos preferred", videosPath, videosBody, []domain.Account{relay, ark, third}, third.ID, false},
		{"ark fallback", arkPath, arkBody, []domain.Account{relay, third}, third.ID, false},
		{"videos fallback", videosPath, videosBody, []domain.Account{relay, ark}, ark.ID, false},
		{"ark alias", "/v1/contents/generations/tasks", arkBody, []domain.Account{third}, third.ID, false},
		{"videos alias", "/videos", videosBody, []domain.Account{ark}, ark.ID, false},
		{"ark rejects relay", arkPath, arkBody, []domain.Account{relay}, 0, false},
		{"videos rejects relay", videosPath, videosBody, []domain.Account{relay}, 0, false},
		{"ark 429 stays on ark", arkPath, arkBody, []domain.Account{ark, third}, ark.ID, true},
		{"videos 429 stays on videos", videosPath, videosBody, []domain.Account{ark, third}, third.ID, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newVideoRouteHarness(t, false, domain.PlatformMultimodal, tc.accounts)
			h.cfg.RunMode = config.RunModeSimple
			h.apiKeyRepo.keys["sk-video-alice"].Group.AllowImageGeneration = true
			h.upstream.customReply = func(_ int64, _ *http.Request, _ []byte) *http.Response {
				code, payload := http.StatusOK, `{"id":"upstream-1"}`
				if tc.limited {
					code, payload = http.StatusTooManyRequests, `{"error":{"message":"rate limited"}}`
				}
				return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(payload))}
			}
			r := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Authorization", "Bearer sk-video-alice")
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.router.ServeHTTP(w, r)
			calls := h.upstream.snapshot()
			h.concurrencyRaw.mu.Lock()
			slots := len(h.concurrencyRaw.userSlots[901])
			h.concurrencyRaw.mu.Unlock()
			require.Zero(t, slots)
			if tc.want == 0 {
				require.Equal(t, 503, w.Code, w.Body.String())
				require.Empty(t, calls)
				return
			}
			require.Len(t, calls, 1)
			call := calls[0]
			require.Equal(t, tc.want, call.accountID)
			require.Equal(t, "POST", call.method)
			if tc.limited {
				require.Equal(t, http.StatusTooManyRequests, w.Code, w.Body.String())
				return
			}
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			wire := gjson.ParseBytes(call.body)
			require.Equal(t, mapped, wire.Get("model").Str)
			if tc.want == ark.ID {
				require.Equal(t, "https://media.example"+arkPath, call.url)
				require.Equal(t, "pan", wire.Get("content.0.text").Str)
				require.Equal(t, "9:16", wire.Get("ratio").Str)
				require.Equal(t, int64(6), wire.Get("duration").Int())
			} else {
				require.Equal(t, "https://media.example"+videosPath, call.url)
				require.Equal(t, "pan", wire.Get("prompt").Str)
				require.Equal(t, "720p", wire.Get("resolution").Str)
				require.False(t, wire.Get("size").Exists())
				require.Equal(t, "6", wire.Get("seconds").Str)
			}
			result := gjson.ParseBytes(w.Body.Bytes())
			require.NotEmpty(t, result.Get("id").Str)
			if tc.body == arkBody {
				require.Len(t, result.Map(), 1)
			} else {
				require.Equal(t, "queued", result.Get("status").Str)
				require.Equal(t, result.Get("id").Str, result.Get("task_id").Str)
			}
		})
	}
}

type videoLimitSnapshot struct {
	ports.CustomModelConfigRepository
	limits   map[string]any
	protocol string
}

func (v videoLimitSnapshot) LoadRuntimeSnapshot(context.Context) (*domain.CustomModelRuntimeSnapshot, error) {
	return &domain.CustomModelRuntimeSnapshot{Enabled: true, Configs: []domain.CustomModelConfig{{
		ModelName: "movie", Capabilities: []string{"video"}, VideoAPIType: v.protocol, MediaLimits: v.limits,
	}}}, nil
}

func TestVideoReferenceAdmissionAcrossRoutes(t *testing.T) {
	for _, tc := range []struct{ path, protocol, fields string }{
		{"/v1/videos/generations", "", "\"reference_images\":[{\"image_url\":\"https://cdn.example/a.png\"}]"},
		{"/videos/generations", "grok", "\"image\":{\"url\":\"https://cdn.example/a.png\"}"},
		{"/v1/videos/generations", "agnes", "\"first_frame\":\"https://cdn.example/a.png\""},
		{"/v1/videos/generations", "third_party_video", "\"reference_audios\":[\"https://cdn.example/a.mp3\"]"},
		{"/v1/videos", "", "\"video_urls\":[\"https://cdn.example/a.mp4\"]"},
		{"/videos", "", "\"image_urls\":[\"https://cdn.example/a.png\"]"},
		{"/v1/videos/edits", "", "\"referenceVideos\":[\"https://cdn.example/a.mp4\"]"},
		{"/v1/videos/extensions", "", "\"video_url\":\"https://cdn.example/a.mp4\""},
		{"/api/v3/contents/generations/tasks", "", ""},
		{"/v1/contents/generations/tasks", "", ""},
	} {
		t.Run(tc.path+tc.protocol, func(t *testing.T) {
			h := newVideoRouteHarness(t, false, domain.PlatformMultimodal, nil)
			h.cfg.RunMode = config.RunModeSimple
			h.apiKeyRepo.keys["sk-video-alice"].Group.AllowImageGeneration = true
			h.openAIGateway.SetRuntimeDependencies(catalog.NewCustomModelConfigService(videoLimitSnapshot{
				limits: map[string]any{"allow_upload": false}, protocol: tc.protocol,
			}), nil, nil)
			body := fmt.Sprintf("{\"model\":\"movie\",\"prompt\":\"hello\",\"stream\":true,%s}", tc.fields)
			if tc.fields == "" {
				body = "{\"model\":\"movie\",\"content\":[{\"type\":\"text\",\"text\":\"hello\"},{\"type\":\"image_url\",\"role\":\"first_frame\",\"image_url\":{\"url\":\"https://cdn.example/a.png\"}}]}"
			}
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer sk-video-alice")
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.router.ServeHTTP(w, req)
			require.Empty(t, h.upstream.snapshot())
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Equal(t, "CUSTOM_MODEL_MEDIA_LIMIT_EXCEEDED", gjson.Get(w.Body.String(), "error.code").Str, w.Body.String())
			require.NotContains(t, w.Body.String(), "cdn.example")
		})
	}
}

func TestVideoMappedReferenceLimitsBeforeUpstream(t *testing.T) {
	acc := domain.Account{ID: 10, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive,
		Schedulable: true, GroupIDs: []int64{7100}, Concurrency: 4, Priority: 1, Credentials: map[string]any{
			"api_key": "mock", "media_protocol": mediaprotocol.ThirdPartyVideo, "base_url": "https://media.example",
			"model_mapping": map[string]any{"movie": "yb-seedance-2.0-fast-nv-15s"},
		}}
	for _, stream := range []bool{false, true} {
		for _, path := range []string{"/v1/videos", "/v1/videos/generations"} {
			h := newVideoRouteHarness(t, false, domain.PlatformMultimodal, []domain.Account{acc})
			h.cfg.RunMode = config.RunModeSimple
			h.apiKeyRepo.keys["sk-video-alice"].Group.AllowImageGeneration = true
			raw, err := json.Marshal(map[string]any{"model": "movie", "prompt": "sky", "duration": 6, "stream": stream, "videos": []string{"https://cdn.example/ref.mp4"}})
			require.NoError(t, err)
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
			req.Header.Set("Authorization", "Bearer sk-video-alice")
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.router.ServeHTTP(w, req)
			require.Empty(t, h.upstream.snapshot())
			require.Contains(t, w.Body.String(), "does not accept reference videos", path)
			require.NotContains(t, w.Body.String(), "yb-seedance")
			if !stream {
				require.Equal(t, http.StatusBadRequest, w.Code)
			}
			h.concurrencyRaw.mu.Lock()
			slots := len(h.concurrencyRaw.userSlots[901])
			h.concurrencyRaw.mu.Unlock()
			require.Zero(t, slots)
		}
	}
}

func TestChannelVideoRulesAppliedWithoutCustomModels(t *testing.T) {
	rules := map[string]any{
		"movie": map[string]any{"note": "private ops memo", "limits": map[string]any{
			"file_types": []any{"image"}, "max_files": map[string]any{"image": 1}, "min_files": map[string]any{"image": 1},
			"reference_source": "url", "max_prompt_chars": 5, "duration": map[string]any{"min": 4, "max": 45},
			"resolutions": []any{"720p"}, "aspect_ratios": []any{"16:9"},
		}},
	}
	repo := &videoRouteChannelRepo{channels: []domain.Channel{{ID: 1, Status: domain.StatusActive, GroupIDs: []int64{7100},
		FeaturesConfig: map[string]any{catalog.VideoRulesKey: map[string]any{domain.PlatformMultimodal: rules}},
	}}, platforms: map[int64]string{7100: domain.PlatformMultimodal}}
	channels := routing.NewChannelService(repo, nil, nil, nil)
	acc := domain.Account{ID: 10, Type: domain.AccountTypeAPIKey, Platform: domain.PlatformMultimodal, Status: domain.StatusActive,
		Schedulable: true, GroupIDs: []int64{7100}, Concurrency: 4, Priority: 1, Credentials: map[string]any{
			"media_protocol": mediaprotocol.ThirdPartyVideo, "api_key": "mock", "base_url": "https://media.example",
			"model_mapping": map[string]any{"movie": "vendor/opaque", "other": "vendor/opaque"}}}
	for _, path := range []string{"/v1/videos", "/v1/videos/generations", "/videos/generations", "/api/v3/contents/generations/tasks"} {
		t.Run(path, func(t *testing.T) {
			h := newVideoRouteHarness(t, false, domain.PlatformMultimodal, []domain.Account{acc}, videoRouteOptions{channelSvc: channels})
			h.cfg.RunMode = config.RunModeSimple
			h.apiKeyRepo.keys["sk-video-alice"].Group.AllowImageGeneration = true
			h.upstream.customReply = func(_ int64, _ *http.Request, _ []byte) *http.Response {
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader("{\"id\":\"job1\"}"))}
			}
			post := func(payload map[string]any) *httptest.ResponseRecorder {
				body, err := json.Marshal(payload)
				require.NoError(t, err)
				request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Authorization", "Bearer sk-video-alice")
				w := httptest.NewRecorder()
				h.router.ServeHTTP(w, request)
				require.NotContains(t, w.Body.String(), "private ops memo")
				return w
			}
			if strings.Contains(path, "contents") {
				res := post(map[string]any{"model": "movie", "content": []any{map[string]any{"type": "text", "text": "x"}}})
				require.Equal(t, 400, res.Code, res.Body.String())
				require.Empty(t, h.upstream.snapshot())
				return
			}
			base := func() map[string]any {
				return map[string]any{"model": "movie", "duration": 45, "prompt": "🌅海", "resolution": "720p", "images": []string{"https://cdn.example/a.png"}}
			}
			for k, v := range map[string]any{"duration": 3, "resolution": "1080p", "prompt": "123456", "aspect_ratio": "9:16", "images": []string{}, "audios": []string{"https://cdn.example/s.mp3"}, "reference_image_urls": []string{"https://cdn.example/2.png"}} {
				payload := base()
				payload[k] = v
				payload["stream"] = true
				w := post(payload)
				require.Equal(t, 400, w.Code, "%s %s", k, w.Body.String())
				require.Empty(t, h.upstream.snapshot())
			}
			w := post(base())
			require.Equal(t, 200, w.Code, w.Body.String())
			calls := h.upstream.snapshot()
			require.Len(t, calls, 1)
			require.Equal(t, "45", gjson.GetBytes(calls[0].body, "seconds").Str)
			require.Equal(t, "vendor/opaque", gjson.GetBytes(calls[0].body, "model").Str)
			require.False(t, gjson.GetBytes(calls[0].body, "note").Exists())
			require.False(t, gjson.GetBytes(calls[0].body, "limits").Exists())
		})
	}
}
