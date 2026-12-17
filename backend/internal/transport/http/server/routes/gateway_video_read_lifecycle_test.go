package routes

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGatewayVideoReadDisabledByDefaultAndNoRegression(t *testing.T) {
	accounts := []service.Account{newOAuthVideoTestAccount(101, 1, nil)}
	h := newVideoRouteHarness(t, false, service.PlatformOpenAI, accounts)

	// Unauthenticated POST /v1/files returns 401.
	wUnauth := httptest.NewRecorder()
	h.router.ServeHTTP(wUnauth, buildMultipartMP4Request(t, "/v1/files", "", routeTestMP4Bytes()))
	require.Equal(t, http.StatusUnauthorized, wUnauth.Code)
	require.Equal(t, "API_KEY_REQUIRED", gjson.GetBytes(wUnauth.Body.Bytes(), "code").String())

	// Authenticated POST /v1/files returns 404 when disabled.
	wUpload := httptest.NewRecorder()
	h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
	require.Equal(t, http.StatusNotFound, wUpload.Code)

	// Authenticated DELETE /v1/files/:file_id returns 404 when disabled.
	wDel := httptest.NewRecorder()
	delReq := httptest.NewRequest(http.MethodDelete, "/v1/files/file-00112233445566778899aabb", nil)
	delReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wDel, delReq)
	require.Equal(t, http.StatusNotFound, wDel.Code)

	// Ordinary non-video /v1/responses traffic (even mentioning video_read in text) continues to work unaffected.
	wResp := httptest.NewRecorder()
	respReq := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{
		"model": "gpt-5.4",
		"input": [{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "hello video_read and input_video_reference in plain text"}]}]
	}`))
	respReq.Header.Set("Content-Type", "application/json")
	respReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wResp, respReq)
	require.Equal(t, http.StatusOK, wResp.Code, "%s", wResp.Body.String())
	require.Equal(t, "plain response", gjson.GetBytes(wResp.Body.Bytes(), "output.0.content.0.text").String())
}

func TestGatewayVideoReadEndToEndLifecycleOwnershipAndMixedPool(t *testing.T) {
	// Account 100 has higher priority (1) than OAuth account 101 (priority 2),
	// verifying that video_read skips AccountTypeAPIKey and selects OAuth.
	apiKeyAccount := service.Account{
		ID:          100,
		Name:        "apikey-primary",
		Platform:    service.PlatformOpenAI,
		Type:        service.AccountTypeAPIKey,
		Status:      service.StatusActive,
		Schedulable: true,
		Concurrency: 4,
		Priority:    1,
		Credentials: map[string]any{"api_key": "sk-upstream"},
		GroupIDs:    []int64{7100},
		AccountGroups: []service.AccountGroup{
			{AccountID: 100, GroupID: 7100, Priority: 1},
		},
	}
	oauthAccount := newOAuthVideoTestAccount(101, 2, nil)
	h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{apiKeyAccount, oauthAccount})

	// 1. Alice uploads an MP4 via POST /v1/files.
	wUpload := httptest.NewRecorder()
	h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
	require.Equal(t, http.StatusOK, wUpload.Code)
	fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()
	require.True(t, strings.HasPrefix(fileID, "file-"))
	require.Equal(t, "user_data", gjson.GetBytes(wUpload.Body.Bytes(), "purpose").String())

	videoReqPayload := `{
		"model": "gpt-5.4",
		"instructions": "Inspect the uploaded video.",
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{
			"type": "message",
			"role": "user",
			"content": [
				{"type": "input_text", "text": "Verify frames."},
				{"type": "input_video_reference", "execution": "server", "file_id": "` + fileID + `"}
			]
		}]
	}`

	// 2. Bob cannot reference Alice's staged file on /v1/responses or DELETE it.
	wBobResp := httptest.NewRecorder()
	bobRespReq := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(videoReqPayload))
	bobRespReq.Header.Set("Content-Type", "application/json")
	bobRespReq.Header.Set("Authorization", "Bearer sk-video-bob")
	h.router.ServeHTTP(wBobResp, bobRespReq)
	require.Equal(t, http.StatusNotFound, wBobResp.Code)
	require.Empty(t, h.upstream.snapshot())

	wBobDel := httptest.NewRecorder()
	bobDelReq := httptest.NewRequest(http.MethodDelete, "/v1/files/"+fileID, nil)
	bobDelReq.Header.Set("Authorization", "Bearer sk-video-bob")
	h.router.ServeHTTP(wBobDel, bobDelReq)
	require.Equal(t, http.StatusNotFound, wBobDel.Code)

	// 3. Client-defined function tool named video_read is NOT hijacked by the hosted bridge.
	wClientFn := httptest.NewRecorder()
	clientFnReq := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{
		"model": "gpt-5.4",
		"tools": [{"type": "function", "name": "video_read", "parameters": {"type": "object"}}],
		"input": [{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "hello"}]}]
	}`))
	clientFnReq.Header.Set("Content-Type", "application/json")
	clientFnReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wClientFn, clientFnReq)
	require.Equal(t, http.StatusOK, wClientFn.Code)
	// Selected higher-priority APIKey account 100 for ordinary request.
	require.Equal(t, int64(100), h.upstream.snapshot()[0].accountID)

	// 3b. Compaction subpath /v1/responses/compact rejects hosted video_read with 400 before touching upstream.
	callsBeforeCompact := len(h.upstream.snapshot())
	wCompact := httptest.NewRecorder()
	compactReq := httptest.NewRequest(http.MethodPost, "/v1/responses/compact", strings.NewReader(videoReqPayload))
	compactReq.Header.Set("Content-Type", "application/json")
	compactReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wCompact, compactReq)
	require.Equal(t, http.StatusBadRequest, wCompact.Code)
	require.Len(t, h.upstream.snapshot(), callsBeforeCompact)

	// 4. Alice runs hosted video_read: APIKey account 100 is skipped and OAuth account 101 executes all steps.
	wAliceResp := httptest.NewRecorder()
	aliceRespReq := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(videoReqPayload))
	aliceRespReq.Header.Set("Content-Type", "application/json")
	aliceRespReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wAliceResp, aliceRespReq)
	require.Equal(t, http.StatusOK, wAliceResp.Code)
	require.Equal(t, "application/json", wAliceResp.Header().Get("Content-Type"))
	require.Equal(t, "video_read_call", gjson.GetBytes(wAliceResp.Body.Bytes(), "output.0.type").String())
	require.Equal(t, "Video verified on account 101", gjson.GetBytes(wAliceResp.Body.Bytes(), "output.1.content.0.text").String())

	for _, call := range h.upstream.snapshot()[1:] {
		require.Equal(t, int64(101), call.accountID)
	}

	// 5. Even if Alice's balance drops to 0, DELETE /v1/files/:file_id succeeds so cleanup never strands quota.
	h.apiKeyRepo.setBalance("sk-video-alice", 0)
	wNoBalResp := httptest.NewRecorder()
	noBalReq := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(videoReqPayload))
	noBalReq.Header.Set("Content-Type", "application/json")
	noBalReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wNoBalResp, noBalReq)
	require.Equal(t, http.StatusForbidden, wNoBalResp.Code)

	wAliceDel := httptest.NewRecorder()
	aliceDelReq := httptest.NewRequest(http.MethodDelete, "/v1/files/"+fileID, nil)
	aliceDelReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wAliceDel, aliceDelReq)
	require.Equal(t, http.StatusOK, wAliceDel.Code)
	require.True(t, gjson.GetBytes(wAliceDel.Body.Bytes(), "deleted").Bool())

	// Restore balance and confirm deleted file now returns 404.
	h.apiKeyRepo.setBalance("sk-video-alice", 50)
	wAfterDel := httptest.NewRecorder()
	afterDelReq := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(videoReqPayload))
	afterDelReq.Header.Set("Content-Type", "application/json")
	afterDelReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wAfterDel, afterDelReq)
	require.Equal(t, http.StatusNotFound, wAfterDel.Code)
}

func TestGatewayVideoReadCompositePoolNarrowsToOpenAIOAuth(t *testing.T) {
	anthropicAccount := service.Account{
		ID:          201,
		Name:        "claude-member",
		Platform:    service.PlatformAnthropic,
		Type:        service.AccountTypeAPIKey,
		Status:      service.StatusActive,
		Schedulable: true,
		Concurrency: 4,
		Priority:    1,
		Credentials: map[string]any{
			"api_key":  "sk-ant",
			"base_url": "https://anthropic-fake.test",
			"model_mapping": map[string]any{
				"shared-multimodal": "claude-sonnet-4-5",
			},
		},
		GroupIDs: []int64{7100},
		AccountGroups: []service.AccountGroup{
			{AccountID: 201, GroupID: 7100, Priority: 1},
		},
	}
	openAIOAuthAccount := newOAuthVideoTestAccount(202, 2, map[string]any{
		"shared-multimodal": "gpt-5.4",
	})

	h := newVideoRouteHarness(t, true, service.PlatformComposite, []service.Account{anthropicAccount, openAIOAuthAccount})

	wUpload := httptest.NewRecorder()
	h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/files", "sk-video-alice", routeTestMP4Bytes()))
	require.Equal(t, http.StatusOK, wUpload.Code)
	fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

	wResp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{
		"model": "shared-multimodal",
		"instructions": "Inspect the uploaded video.",
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{
			"type": "message",
			"role": "user",
			"content": [
				{"type": "input_text", "text": "Verify frames."},
				{"type": "input_video_reference", "execution": "server", "file_id": "`+fileID+`"}
			]
		}]
	}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wResp, req)

	require.Equal(t, http.StatusOK, wResp.Code, "%s", wResp.Body.String())
	require.Equal(t, "shared-multimodal", gjson.GetBytes(wResp.Body.Bytes(), "model").String())
	require.Equal(t, "Video verified on account 202", gjson.GetBytes(wResp.Body.Bytes(), "output.1.content.0.text").String())
	for _, call := range h.upstream.snapshot() {
		require.Equal(t, int64(202), call.accountID)
	}

	// When the video_read bridge is disabled, composite pool routing does NOT
	// reject a non-OpenAI pool at composite admission for video_read narrowing.
	deepseekAccount := service.Account{
		ID:          211,
		Name:        "deepseek-member",
		Platform:    service.PlatformDeepseek,
		Type:        service.AccountTypeAPIKey,
		Status:      service.StatusActive,
		Schedulable: true,
		Concurrency: 4,
		Priority:    1,
		Credentials: map[string]any{
			"api_key":  "sk-ds",
			"base_url": "https://deepseek-fake.test/v1",
			"model_mapping": map[string]any{
				"shared-non-openai": "deepseek-chat",
			},
		},
		GroupIDs: []int64{7100},
		AccountGroups: []service.AccountGroup{
			{AccountID: 211, GroupID: 7100, Priority: 1},
		},
	}
	openCodeAccount := service.Account{
		ID:          212,
		Name:        "opencode-member",
		Platform:    service.PlatformOpenCodeGo,
		Type:        service.AccountTypeAPIKey,
		Status:      service.StatusActive,
		Schedulable: true,
		Concurrency: 4,
		Priority:    2,
		Credentials: map[string]any{
			"api_key":  "sk-oc",
			"base_url": "https://opencode-fake.test/v1",
			"model_mapping": map[string]any{
				"shared-non-openai": "glm-5",
			},
		},
		GroupIDs: []int64{7100},
		AccountGroups: []service.AccountGroup{
			{AccountID: 212, GroupID: 7100, Priority: 2},
		},
	}
	disabledComposite := newVideoRouteHarness(t, false, service.PlatformComposite, []service.Account{deepseekAccount, openCodeAccount})
	wDisabled := httptest.NewRecorder()
	disabledReq := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{
		"model": "shared-non-openai",
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "hi"}, {"type": "input_video_reference", "execution": "server", "file_id": "file-00112233445566778899aabb"}]}]
	}`))
	disabledReq.Header.Set("Content-Type", "application/json")
	disabledReq.Header.Set("Authorization", "Bearer sk-video-alice")
	disabledComposite.router.ServeHTTP(wDisabled, disabledReq)
	require.NotContains(t, wDisabled.Body.String(), "has no OpenAI account in this composite group to support video_read")
}

func TestGatewayVideoReadFailoverBoundaryPreVsPostUpload(t *testing.T) {
	t.Run("pre-upload 429 on file create fails over to second oauth account", func(t *testing.T) {
		acc1 := newOAuthVideoTestAccount(301, 1, nil)
		acc2 := newOAuthVideoTestAccount(302, 2, nil)
		h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{acc1, acc2})

		h.upstream.customReply = func(accountID int64, req *http.Request, _ []byte) *http.Response {
			if accountID == 301 && req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files" {
				return &http.Response{
					StatusCode: http.StatusTooManyRequests,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"rate limited before upload"}}`)),
				}
			}
			return nil
		}

		wUpload := httptest.NewRecorder()
		h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpload.Code)
		fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

		wResp := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{
			"model": "gpt-5.4",
			"instructions": "Inspect the uploaded video.",
			"tools": [{"type": "video_read", "execution": "server"}],
			"input": [{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Verify frames."}, {"type": "input_video_reference", "execution": "server", "file_id": "`+fileID+`"}]}]
		}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer sk-video-alice")
		h.router.ServeHTTP(wResp, req)

		require.Equal(t, http.StatusOK, wResp.Code, "%s", wResp.Body.String())
		require.Equal(t, "Video verified on account 302", gjson.GetBytes(wResp.Body.Bytes(), "output.1.content.0.text").String())
		calls := h.upstream.snapshot()
		require.Greater(t, len(calls), 2)
		require.Equal(t, int64(301), calls[0].accountID)
		require.Equal(t, int64(302), calls[1].accountID)
	})

	for _, tc := range []struct {
		name           string
		failStage      string
		upstreamStatus int
		wantClientCode int
	}{
		{
			name:           "post-upload 429 on finalize stops without cross-account replay",
			failStage:      "finalize",
			upstreamStatus: http.StatusTooManyRequests,
			wantClientCode: http.StatusTooManyRequests,
		},
		{
			name:           "post-upload 401 on codex turn stops without cross-account replay",
			failStage:      "codex",
			upstreamStatus: http.StatusUnauthorized,
			wantClientCode: http.StatusBadGateway,
		},
		{
			name:           "post-upload 502 on mcp view stops without cross-account replay",
			failStage:      "mcp",
			upstreamStatus: http.StatusBadGateway,
			wantClientCode: http.StatusBadGateway,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acc1 := newOAuthVideoTestAccount(401, 1, nil)
			acc2 := newOAuthVideoTestAccount(402, 2, nil)
			h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{acc1, acc2})

			h.upstream.customReply = func(_ int64, req *http.Request, body []byte) *http.Response {
				hit := (tc.failStage == "finalize" && strings.HasSuffix(req.URL.Path, "/uploaded")) ||
					(tc.failStage == "codex" && strings.Contains(req.URL.Path, "/codex/responses")) ||
					(tc.failStage == "mcp" && req.URL.Path == "/backend-api/ps/mcp" && gjson.GetBytes(body, "method").String() == "tools/call")
				if hit {
					return &http.Response{
						StatusCode: tc.upstreamStatus,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"post upload failure"}}`)),
					}
				}
				return nil
			}

			wUpload := httptest.NewRecorder()
			h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
			require.Equal(t, http.StatusOK, wUpload.Code)
			fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

			wResp := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{
				"model": "gpt-5.4",
				"instructions": "Inspect the uploaded video.",
				"tools": [{"type": "video_read", "execution": "server"}],
				"input": [{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Verify frames."}, {"type": "input_video_reference", "execution": "server", "file_id": "`+fileID+`"}]}]
			}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer sk-video-alice")
			h.router.ServeHTTP(wResp, req)

			require.Equal(t, tc.wantClientCode, wResp.Code)
			for _, call := range h.upstream.snapshot() {
				require.Equal(t, int64(401), call.accountID, "must never replay uploaded media onto second account")
			}
		})
	}
}
