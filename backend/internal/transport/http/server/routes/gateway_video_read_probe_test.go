package routes

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGatewayVideoReadDynamicPlanProbeFailoverAndFutureSupport(t *testing.T) {
	newPlanAccount := func(id int64, priority int, planType string) domain.Account {
		acc := newOAuthVideoTestAccount(id, priority, map[string]any{"gpt-5.4": "gpt-5.4"})
		acc.Credentials["plan_type"] = planType
		acc.Extra = map[string]any{domain.CodexVideoReadBridgeExtraKey: true}
		return acc
	}

	postVideoRead := func(h *videoRouteHarness, fileID string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(fmt.Sprintf(`{
			"model": "gpt-5.4",
			"tools": [{"type": "video_read", "execution": "server"}],
			"input": [{"type": "message", "role": "user", "content": [
				{"type": "input_text", "text": "Verify frames."},
				{"type": "input_video_reference", "execution": "server", "file_id": %q}
			]}]
		}`, fileID)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer sk-video-alice")
		h.router.ServeHTTP(w, req)
		return w
	}

	t.Run("mixed Team + Plus pool probes Team before upload, fails over cleanly to Plus, skips Team on next video_read, and keeps Team healthy for text", func(t *testing.T) {
		accTeam := newPlanAccount(9101, 1, "self_serve_business_prolite")
		accPlus := newPlanAccount(9102, 2, "plus")
		h := newVideoRouteHarness(t, true, domain.PlatformOpenAI, []domain.Account{accTeam, accPlus})

		h.upstream.customReply = func(accountID int64, req *http.Request, body []byte) *http.Response {
			if accountID == 9101 && req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp" && gjson.GetBytes(body, "method").String() == "tools/list" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":100,"result":{"tools":[{"name":"automations.peek"}]}}`)),
				}
			}
			return nil
		}

		wUpload := httptest.NewRecorder()
		h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code)
		fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

		// Request 1: probes Team (1 tools/list call, 0 uploads, 0 Codex turns), fails over to Plus.
		w1 := postVideoRead(h, fileID)
		require.Equal(t, http.StatusOK, w1.Code, "%s", w1.Body.String())
		require.Equal(t, "Video verified on account 9102", gjson.GetBytes(w1.Body.Bytes(), "output.1.content.0.text").String())

		callsAfterFirst := h.upstream.snapshot()
		var teamCallsFirst int
		for _, c := range callsAfterFirst {
			if c.accountID == 9101 {
				teamCallsFirst++
				require.Equal(t, "https://chatgpt.com/backend-api/ps/mcp", c.url, "Team account must never receive video upload or inference")
				require.Equal(t, "tools/list", gjson.GetBytes(c.body, "method").String())
			}
		}
		require.Equal(t, 1, teamCallsFirst)

		// Request 2: negative cache warm -> scheduler vetoes Team directly (0 additional calls to 9101).
		w2 := postVideoRead(h, fileID)
		require.Equal(t, http.StatusOK, w2.Code, "%s", w2.Body.String())
		require.Equal(t, "Video verified on account 9102", gjson.GetBytes(w2.Body.Bytes(), "output.1.content.0.text").String())
		var teamCallsSecond int
		for _, c := range h.upstream.snapshot() {
			if c.accountID == 9101 {
				teamCallsSecond++
			}
		}
		require.Equal(t, 1, teamCallsSecond, "cached unsupported Team account must be skipped at selection time")

		// Ordinary non-video Responses request must still route to higher-priority Team account 9101.
		wPlain := httptest.NewRecorder()
		reqPlain := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","stream":false,"input":"hello"}`))
		reqPlain.Header.Set("Content-Type", "application/json")
		reqPlain.Header.Set("Authorization", "Bearer sk-video-alice")
		h.router.ServeHTTP(wPlain, reqPlain)
		require.Equal(t, http.StatusOK, wPlain.Code, "%s", wPlain.Body.String())
		lastCall := h.upstream.snapshot()[len(h.upstream.snapshot())-1]
		require.Equal(t, int64(9101), lastCall.accountID, "Team account general scheduler health must remain unaffected")
	})

	t.Run("Team account works automatically if upstream enables video_understanding in the future and caches positive result", func(t *testing.T) {
		accTeamFuture := newPlanAccount(9201, 1, "self_serve_business_prolite")
		h := newVideoRouteHarness(t, true, domain.PlatformOpenAI, []domain.Account{accTeamFuture})

		var toolsListCount int
		h.upstream.customReply = func(accountID int64, req *http.Request, body []byte) *http.Response {
			if accountID == 9201 && req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp" && gjson.GetBytes(body, "method").String() == "tools/list" {
				toolsListCount++
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":100,"result":{"tools":[{"name":"video_understanding.video_view"}]}}`)),
				}
			}
			return nil
		}

		wUpload := httptest.NewRecorder()
		h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code)
		fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

		w1 := postVideoRead(h, fileID)
		require.Equal(t, http.StatusOK, w1.Code, "%s", w1.Body.String())
		require.Equal(t, "Video verified on account 9201", gjson.GetBytes(w1.Body.Bytes(), "output.1.content.0.text").String())
		require.Equal(t, 1, toolsListCount)

		// Second request reuses positive cache without repeating tools/list preflight.
		w2 := postVideoRead(h, fileID)
		require.Equal(t, http.StatusOK, w2.Code, "%s", w2.Body.String())
		require.Equal(t, 1, toolsListCount)
	})

	t.Run("Team-only pool returns clear 422 on both cold probe and warm cache, and recovers after invalidation + rollout", func(t *testing.T) {
		accTeamOnly := newPlanAccount(9301, 1, "team")
		h := newVideoRouteHarness(t, true, domain.PlatformOpenAI, []domain.Account{accTeamOnly})

		var rolledOut bool
		h.upstream.customReply = func(_ int64, req *http.Request, body []byte) *http.Response {
			if req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp" && gjson.GetBytes(body, "method").String() == "tools/list" {
				if rolledOut {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":100,"result":{"tools":[{"name":"video_understanding.video_view"}]}}`)),
					}
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":100,"result":{"tools":[]}}`)),
				}
			}
			return nil
		}

		wUpload := httptest.NewRecorder()
		h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code)
		fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

		// Cold probe -> 422 with clear plan explanation, 0 video bytes uploaded.
		wCold := postVideoRead(h, fileID)
		require.Equal(t, http.StatusUnprocessableEntity, wCold.Code, "%s", wCold.Body.String())
		require.Equal(t, gatewaycore.OpenAIVideoReadToolUnsupportedMessage, gjson.GetBytes(wCold.Body.Bytes(), "error.message").String())
		require.Len(t, h.upstream.snapshot(), 1)

		// Warm negative cache -> immediate 422 with same message (0 new upstream calls).
		wWarm := postVideoRead(h, fileID)
		require.Equal(t, http.StatusUnprocessableEntity, wWarm.Code, "%s", wWarm.Body.String())
		require.Equal(t, gatewaycore.OpenAIVideoReadToolUnsupportedMessage, gjson.GetBytes(wWarm.Body.Bytes(), "error.message").String())
		require.Len(t, h.upstream.snapshot(), 1)

		// Simulate admin cache invalidation + upstream enabling video_understanding.
		rolledOut = true
		h.openAIGateway.InvalidateVideoOptInCache()
		wRecovered := postVideoRead(h, fileID)
		require.Equal(t, http.StatusOK, wRecovered.Code, "%s", wRecovered.Body.String())
		require.Equal(t, "Video verified on account 9301", gjson.GetBytes(wRecovered.Body.Bytes(), "output.1.content.0.text").String())
	})

	t.Run("Plus 429 followed by unsupported Team preserves 429 rate-limit response", func(t *testing.T) {
		accPlus := newPlanAccount(9401, 1, "plus")
		accTeam := newPlanAccount(9402, 2, "team")
		h := newVideoRouteHarness(t, true, domain.PlatformOpenAI, []domain.Account{accPlus, accTeam})

		h.upstream.customReply = func(accountID int64, req *http.Request, body []byte) *http.Response {
			if accountID == 9401 && req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files" {
				return &http.Response{
					StatusCode: http.StatusTooManyRequests,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"rate limited"}}`)),
				}
			}
			if accountID == 9402 && req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp" && gjson.GetBytes(body, "method").String() == "tools/list" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":100,"result":{"tools":[]}}`)),
				}
			}
			return nil
		}

		wUpload := httptest.NewRecorder()
		h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code)
		fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

		w := postVideoRead(h, fileID)
		require.Equal(t, http.StatusTooManyRequests, w.Code, "%s", w.Body.String())
	})

	t.Run("unprobed Plus account hitting -32001 at View time returns 422 without post-upload replay and caches exclusion for next call", func(t *testing.T) {
		accDowngraded := newPlanAccount(9501, 1, "plus")
		accHealthyPlus := newPlanAccount(9502, 2, "plus")
		h := newVideoRouteHarness(t, true, domain.PlatformOpenAI, []domain.Account{accDowngraded, accHealthyPlus})

		h.upstream.customReply = func(accountID int64, req *http.Request, body []byte) *http.Response {
			if accountID == 9501 && req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp" && gjson.GetBytes(body, "method").String() == "tools/call" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"error":{"code":-32001,"message":"Unknown tool","data":{"name":"video_understanding.video_view"}}}`)),
				}
			}
			return nil
		}

		wUpload := httptest.NewRecorder()
		h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code)
		fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

		// First call discovers -32001 post-upload on 9501 -> returns 422 without replaying uploaded media to 9502.
		w1 := postVideoRead(h, fileID)
		require.Equal(t, http.StatusUnprocessableEntity, w1.Code, "%s", w1.Body.String())
		require.Equal(t, gatewaycore.OpenAIVideoReadToolUnsupportedMessage, gjson.GetBytes(w1.Body.Bytes(), "error.message").String())
		for _, c := range h.upstream.snapshot() {
			require.Equal(t, int64(9501), c.accountID)
		}

		// Second call skips cached-unsupported 9501 at selection time and succeeds on 9502.
		w2 := postVideoRead(h, fileID)
		require.Equal(t, http.StatusOK, w2.Code, "%s", w2.Body.String())
		require.Equal(t, "Video verified on account 9502", gjson.GetBytes(w2.Body.Bytes(), "output.1.content.0.text").String())
	})

	t.Run("pool with 6 Team accounts ahead of 1 Plus account reaches Plus on first cold request despite MaxAccountSwitches=3", func(t *testing.T) {
		accounts := make([]domain.Account, 0, 7)
		for i := 1; i <= 6; i++ {
			accounts = append(accounts, newPlanAccount(int64(9600+i), i, "team"))
		}
		accounts = append(accounts, newPlanAccount(9699, 7, "plus"))
		h := newVideoRouteHarness(t, true, domain.PlatformOpenAI, accounts)
		require.Equal(t, 3, h.cfg.Gateway.MaxAccountSwitches)

		h.upstream.customReply = func(accountID int64, req *http.Request, body []byte) *http.Response {
			if accountID < 9699 && req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp" && gjson.GetBytes(body, "method").String() == "tools/list" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":100,"result":{"tools":[]}}`)),
				}
			}
			return nil
		}

		wUpload := httptest.NewRecorder()
		h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code)
		fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

		w := postVideoRead(h, fileID)
		require.Equal(t, http.StatusOK, w.Code, "%s", w.Body.String())
		require.Equal(t, "Video verified on account 9699", gjson.GetBytes(w.Body.Bytes(), "output.1.content.0.text").String())
	})
}
