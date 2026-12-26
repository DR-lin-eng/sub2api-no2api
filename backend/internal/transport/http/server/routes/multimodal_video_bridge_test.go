//go:build unit

package routes

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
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
