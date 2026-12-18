package routes

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGatewayVideoReadAPIKeyCascadingAndFailover(t *testing.T) {
	t.Run("2-hop Sub2API APIKey relay cascades to upstream Sub2API OAuth and cleans up remote staging", func(t *testing.T) {
		upstreamOAuth := newOAuthVideoTestAccount(8801, 1, nil)
		upstreamHarness := newVideoRouteHarness(t, true, domain.PlatformOpenAI, []domain.Account{upstreamOAuth})

		// Higher-priority unopted API key (priority 1) must be skipped; opted-in API key (priority 2)
		// enables staging for the group even when global default is off.
		unoptedAPIKey := domain.Account{
			ID:          8700,
			Name:        "apikey-unopted",
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeAPIKey,
			Status:      domain.StatusActive,
			Schedulable: true,
			Concurrency: 4,
			Priority:    1,
			GroupIDs:    []int64{7100},
			Credentials: map[string]any{
				"api_key":  "sk-unopted",
				"base_url": "https://never-called.example.com",
			},
		}
		relayAPIKey := domain.Account{
			ID:          8701,
			Name:        "apikey-sub2api-relay",
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeAPIKey,
			Status:      domain.StatusActive,
			Schedulable: true,
			Concurrency: 4,
			Priority:    2,
			GroupIDs:    []int64{7100},
			Credentials: map[string]any{
				"api_key":  "sk-video-alice",
				"base_url": "https://upstream-sub2api.internal/v1",
			},
			Extra: map[string]any{
				domain.CodexVideoReadBridgeExtraKey: true,
			},
		}

		downstreamHarness := newVideoRouteHarness(t, false, domain.PlatformOpenAI, []domain.Account{unoptedAPIKey, relayAPIKey})
		downstreamHarness.upstream.customReply = func(accountID int64, req *http.Request, body []byte) *http.Response {
			require.Equal(t, int64(8701), accountID, "unopted API key must never be called for video_read")
			require.Equal(t, "upstream-sub2api.internal", req.URL.Host)

			forwardedReq := httptest.NewRequest(req.Method, req.URL.RequestURI(), bytes.NewReader(body))
			forwardedReq.Header = req.Header.Clone()
			forwardedReq.ContentLength = int64(len(body))
			w := httptest.NewRecorder()
			upstreamHarness.router.ServeHTTP(w, forwardedReq)
			return w.Result()
		}

		// 1. Upload MP4 to downstream Sub2API (/v1/files enabled by API key account opt-in).
		wUpload := httptest.NewRecorder()
		downstreamHarness.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code, "%s", wUpload.Body.String())
		localFileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()
		require.True(t, strings.HasPrefix(localFileID, "file-"))

		// 2. Call downstream /v1/responses -> cascades through upstream /v1/files + /v1/responses -> upstream OAuth account 8801.
		wResp := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(fmt.Sprintf(`{
			"model": "gpt-5.4",
			"instructions": "Cascade inspect.",
			"tools": [{"type": "video_read", "execution": "server"}],
			"input": [{"type": "message", "role": "user", "content": [
				{"type": "input_text", "text": "Verify frames."},
				{"type": "input_video_reference", "execution": "server", "file_id": %q}
			]}]
		}`, localFileID)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer sk-video-alice")
		downstreamHarness.router.ServeHTTP(wResp, req)

		require.Equal(t, http.StatusOK, wResp.Code, "%s", wResp.Body.String())
		require.Equal(t, "Video verified on account 8801", gjson.GetBytes(wResp.Body.Bytes(), "output.1.content.0.text").String())
		require.Equal(t, "video_read_call", gjson.GetBytes(wResp.Body.Bytes(), "output.0.type").String())
		require.Equal(t, int64(130), gjson.GetBytes(wResp.Body.Bytes(), "usage.input_tokens").Int())
		require.Equal(t, int64(25), gjson.GetBytes(wResp.Body.Bytes(), "usage.output_tokens").Int())

		// 3. Downstream must have issued upload -> responses -> delete against upstream Sub2API,
		// and upstream's in-memory VideoStore must already be empty.
		downstreamCalls := downstreamHarness.upstream.snapshot()
		require.Len(t, downstreamCalls, 3)
		require.Equal(t, http.MethodPost, downstreamCalls[0].method)
		require.Equal(t, "https://upstream-sub2api.internal/v1/files", downstreamCalls[0].url)
		require.Equal(t, http.MethodPost, downstreamCalls[1].method)
		require.Equal(t, "https://upstream-sub2api.internal/v1/responses", downstreamCalls[1].url)
		require.Equal(t, "Cascade inspect.", gjson.GetBytes(downstreamCalls[1].body, "instructions").String())
		require.Equal(t, http.MethodDelete, downstreamCalls[2].method)
		require.True(t, strings.HasPrefix(downstreamCalls[2].url, "https://upstream-sub2api.internal/v1/files/file-"))

		// Upstream staged file was already deleted, so retrying DELETE directly on upstream returns 404.
		remoteFileID := strings.TrimPrefix(downstreamCalls[2].url, "https://upstream-sub2api.internal/v1/files/")
		wUpstreamCheck := httptest.NewRecorder()
		reqUpstreamDel := httptest.NewRequest(http.MethodDelete, "/v1/files/"+remoteFileID, nil)
		reqUpstreamDel.Header.Set("Authorization", "Bearer sk-video-alice")
		upstreamHarness.router.ServeHTTP(wUpstreamCheck, reqUpstreamDel)
		require.Equal(t, http.StatusNotFound, wUpstreamCheck.Code)

		// 4. Caller can still clean up its local staged file on downstream.
		wDel := httptest.NewRecorder()
		reqDel := httptest.NewRequest(http.MethodDelete, "/v1/files/"+localFileID, nil)
		reqDel.Header.Set("Authorization", "Bearer sk-video-alice")
		downstreamHarness.router.ServeHTTP(wDel, reqDel)
		require.Equal(t, http.StatusOK, wDel.Code, "%s", wDel.Body.String())
		require.True(t, gjson.GetBytes(wDel.Body.Bytes(), "deleted").Bool())
	})

	t.Run("APIKey /v1/files 404 fails over cleanly to fallback OAuth account", func(t *testing.T) {
		badRelayAPIKey := domain.Account{
			ID:          8710,
			Name:        "apikey-no-files",
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeAPIKey,
			Status:      domain.StatusActive,
			Schedulable: true,
			Concurrency: 4,
			Priority:    1,
			GroupIDs:    []int64{7100},
			Credentials: map[string]any{
				"api_key":  "sk-no-files",
				"base_url": "https://no-files-relay.example.com",
			},
			Extra: map[string]any{
				domain.CodexVideoReadBridgeExtraKey: true,
			},
		}
		fallbackOAuth := newOAuthVideoTestAccount(8711, 2, nil)
		h := newVideoRouteHarness(t, true, domain.PlatformOpenAI, []domain.Account{badRelayAPIKey, fallbackOAuth})
		h.upstream.customReply = func(accountID int64, req *http.Request, _ []byte) *http.Response {
			if accountID == 8710 && req.Method == http.MethodPost && req.URL.String() == "https://no-files-relay.example.com/v1/files" {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"error":{"type":"not_found_error","message":"Files API is not enabled"}}`)),
				}
			}
			return nil
		}

		wUpload := httptest.NewRecorder()
		h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code)
		fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

		wResp := httptest.NewRecorder()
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
		h.router.ServeHTTP(wResp, req)

		require.Equal(t, http.StatusOK, wResp.Code, "%s", wResp.Body.String())
		require.Equal(t, "Video verified on account 8711", gjson.GetBytes(wResp.Body.Bytes(), "output.1.content.0.text").String())
		calls := h.upstream.snapshot()
		require.Greater(t, len(calls), 2)
		require.Equal(t, int64(8710), calls[0].accountID)
		require.Equal(t, int64(8711), calls[1].accountID)
	})

	t.Run("composite group with opted-in OpenAI API key narrows video_read to OpenAI and rejects Anthropic", func(t *testing.T) {
		upstreamOAuth := newOAuthVideoTestAccount(8821, 1, nil)
		upstreamHarness := newVideoRouteHarness(t, true, domain.PlatformOpenAI, []domain.Account{upstreamOAuth})

		accAnthropic := domain.Account{
			ID:          8720,
			Name:        "claude-member",
			Platform:    domain.PlatformAnthropic,
			Type:        domain.AccountTypeAPIKey,
			Status:      domain.StatusActive,
			Schedulable: true,
			Concurrency: 4,
			Priority:    1,
			GroupIDs:    []int64{7100},
			Credentials: map[string]any{
				"api_key":       "sk-ant",
				"model_mapping": map[string]any{"claude-sonnet-4-5": "claude-sonnet-4-5"},
			},
		}
		accOpenAIRelay := domain.Account{
			ID:          8721,
			Name:        "openai-apikey-member",
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeAPIKey,
			Status:      domain.StatusActive,
			Schedulable: true,
			Concurrency: 4,
			Priority:    2,
			GroupIDs:    []int64{7100},
			Credentials: map[string]any{
				"api_key":       "sk-video-alice",
				"base_url":      "https://composite-upstream.internal",
				"model_mapping": map[string]any{"gpt-5.4": "gpt-5.4"},
			},
			Extra: map[string]any{
				domain.CodexVideoReadBridgeExtraKey: true,
			},
		}
		h := newVideoRouteHarness(t, false, domain.PlatformComposite, []domain.Account{accAnthropic, accOpenAIRelay})
		h.upstream.customReply = func(accountID int64, req *http.Request, body []byte) *http.Response {
			require.Equal(t, int64(8721), accountID)
			forwardedReq := httptest.NewRequest(req.Method, req.URL.RequestURI(), bytes.NewReader(body))
			forwardedReq.Header = req.Header.Clone()
			forwardedReq.ContentLength = int64(len(body))
			w := httptest.NewRecorder()
			upstreamHarness.router.ServeHTTP(w, forwardedReq)
			return w.Result()
		}

		wUpload := httptest.NewRecorder()
		h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code, "%s", wUpload.Body.String())
		fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

		wOpenAI := httptest.NewRecorder()
		reqOpenAI := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(fmt.Sprintf(`{
			"model": "gpt-5.4",
			"tools": [{"type": "video_read", "execution": "server"}],
			"input": [{"type": "message", "role": "user", "content": [
				{"type": "input_text", "text": "Verify frames."},
				{"type": "input_video_reference", "execution": "server", "file_id": %q}
			]}]
		}`, fileID)))
		reqOpenAI.Header.Set("Content-Type", "application/json")
		reqOpenAI.Header.Set("Authorization", "Bearer sk-video-alice")
		h.router.ServeHTTP(wOpenAI, reqOpenAI)
		require.Equal(t, http.StatusOK, wOpenAI.Code, "%s", wOpenAI.Body.String())
		require.Equal(t, "Video verified on account 8821", gjson.GetBytes(wOpenAI.Body.Bytes(), "output.1.content.0.text").String())

		wClaude := httptest.NewRecorder()
		reqClaude := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(fmt.Sprintf(`{
			"model": "claude-sonnet-4-5",
			"tools": [{"type": "video_read", "execution": "server"}],
			"input": [{"type": "message", "role": "user", "content": [
				{"type": "input_text", "text": "Verify frames."},
				{"type": "input_video_reference", "execution": "server", "file_id": %q}
			]}]
		}`, fileID)))
		reqClaude.Header.Set("Content-Type", "application/json")
		reqClaude.Header.Set("Authorization", "Bearer sk-video-alice")
		h.router.ServeHTTP(wClaude, reqClaude)
		require.Equal(t, http.StatusBadRequest, wClaude.Code, "%s", wClaude.Body.String())
		require.Contains(t, wClaude.Body.String(), "video_read requires an OpenAI OAuth")
	})
}
