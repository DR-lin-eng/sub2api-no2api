package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	servermiddleware "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type videoRouteSettingRepo struct {
	service.SettingRepository
	values map[string]string
}

func (r *videoRouteSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	if v, ok := r.values[key]; ok {
		return v, nil
	}
	return "", service.ErrSettingNotFound
}

func (r *videoRouteSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := r.values[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

type videoRouteModerationRepo struct {
	service.ContentModerationRepository
}

func (r *videoRouteModerationRepo) CreateLog(context.Context, *service.ContentModerationLog) error {
	return nil
}

func (r *videoRouteModerationRepo) CountFlaggedByUserSince(context.Context, int64, time.Time, bool) (int, error) {
	return 0, nil
}

func (r *videoRouteModerationRepo) CleanupExpiredLogs(context.Context, time.Time, time.Time) (*service.ContentModerationCleanupResult, error) {
	return &service.ContentModerationCleanupResult{}, nil
}

func (r *videoRouteModerationRepo) UpdateLogEmailSent(context.Context, int64, bool) error {
	return nil
}

type videoRouteChannelRepo struct {
	service.ChannelRepository
	channels  []service.Channel
	platforms map[int64]string
}

func (r *videoRouteChannelRepo) ListAll(context.Context) ([]service.Channel, error) {
	return r.channels, nil
}

func (r *videoRouteChannelRepo) GetGroupPlatforms(context.Context, []int64) (map[int64]string, error) {
	return r.platforms, nil
}

func TestGatewayVideoReadSparkSchedulingAndChannelAliasRestoration(t *testing.T) {
	// High-priority account 501 maps gpt-5.4 -> gpt-5.3-codex-spark (unsupported for video_read);
	// lower-priority account 502 maps gpt-5.4 -> gpt-5.4.
	accSpark := newOAuthVideoTestAccount(501, 1, map[string]any{"gpt-5.4": "gpt-5.3-codex-spark", "gpt-5.3-codex-spark": "gpt-5.3-codex-spark"})
	accVideo := newOAuthVideoTestAccount(502, 2, map[string]any{"gpt-5.4": "gpt-5.4"})

	chRepo := &videoRouteChannelRepo{
		channels: []service.Channel{{
			ID:       1,
			Name:     "video-ch",
			Status:   service.StatusActive,
			GroupIDs: []int64{7100},
			ModelMapping: map[string]map[string]string{
				service.PlatformOpenAI: {"video-public-alias": "gpt-5.4"},
			},
		}},
		platforms: map[int64]string{7100: service.PlatformOpenAI},
	}
	chSvc := service.NewChannelService(chRepo, nil, nil, nil)
	h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{accSpark, accVideo}, videoRouteOptions{channelSvc: chSvc})

	wUpload := httptest.NewRecorder()
	h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
	require.Equal(t, http.StatusOK, wUpload.Code)
	fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

	// Request via public channel alias "video-public-alias": must skip Spark-mapped 501,
	// execute on 502, and restore "video-public-alias" in the client response body.
	wResp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{
		"model": "video-public-alias",
		"instructions": "Inspect the uploaded video.",
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Verify frames."}, {"type": "input_video_reference", "execution": "server", "file_id": "`+fileID+`"}]}]
	}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wResp, req)

	require.Equal(t, http.StatusOK, wResp.Code, "%s", wResp.Body.String())
	require.Equal(t, "Video verified on account 502", gjson.GetBytes(wResp.Body.Bytes(), "output.1.content.0.text").String())
	require.Equal(t, "video-public-alias", gjson.GetBytes(wResp.Body.Bytes(), "model").String())
	for _, call := range h.upstream.snapshot() {
		require.Equal(t, int64(502), call.accountID, "Spark-mapped account 501 must be excluded before upload")
	}

	// Direct request for gpt-5.3-codex-spark (only supported by Spark account) must return 400.
	callsBeforeSpark := len(h.upstream.snapshot())
	wSpark := httptest.NewRecorder()
	sparkReq := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{
		"model": "gpt-5.3-codex-spark",
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Verify frames."}, {"type": "input_video_reference", "execution": "server", "file_id": "`+fileID+`"}]}]
	}`))
	sparkReq.Header.Set("Content-Type", "application/json")
	sparkReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wSpark, sparkReq)
	require.Equal(t, http.StatusBadRequest, wSpark.Code, "%s", wSpark.Body.String())
	require.Contains(t, wSpark.Body.String(), "does not support video_read")
	require.Len(t, h.upstream.snapshot(), callsBeforeSpark)
}

func TestGatewayVideoReadAccountOptInCompositeGuardAndStagedDeleteCleanup(t *testing.T) {
	// Global bridgeEnabled is FALSE; opt-in comes solely from OpenAI OAuth account Extra.
	accOAuth := newOAuthVideoTestAccount(601, 1, map[string]any{"gpt-5.4": "gpt-5.4"})
	accOAuth.Extra = map[string]any{"codex_video_read_bridge": true}
	accClaude := service.Account{
		ID:          602,
		Name:        "claude-acc",
		Platform:    service.PlatformAnthropic,
		Type:        service.AccountTypeAPIKey,
		Status:      service.StatusActive,
		Schedulable: true,
		Concurrency: 4,
		GroupIDs:    []int64{7100},
		Credentials: map[string]any{
			"api_key":       "sk-ant",
			"model_mapping": map[string]any{"claude-sonnet-4-5": "claude-sonnet-4-5"},
		},
	}

	h := newVideoRouteHarness(t, false, service.PlatformComposite, []service.Account{accOAuth, accClaude})

	// 1. Upload succeeds because account 601 opted in.
	wUpload := httptest.NewRecorder()
	h.router.ServeHTTP(wUpload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
	require.Equal(t, http.StatusOK, wUpload.Code, "%s", wUpload.Body.String())
	fileID := gjson.GetBytes(wUpload.Body.Bytes(), "id").String()

	// 2. Model routed to non-OpenAI platform in an account-opted-in composite group must be rejected locally with 400.
	wClaude := httptest.NewRecorder()
	claudeReq := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{
		"model": "claude-sonnet-4-5",
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "hi"}, {"type": "input_video_reference", "execution": "server", "file_id": "`+fileID+`"}]}]
	}`))
	claudeReq.Header.Set("Content-Type", "application/json")
	claudeReq.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wClaude, claudeReq)
	require.Equal(t, http.StatusBadRequest, wClaude.Code, "%s", wClaude.Body.String())
	require.Contains(t, wClaude.Body.String(), "video_read requires an OpenAI OAuth")
	require.Empty(t, h.upstream.snapshot())

	// 3. Even if account opt-in is later removed (feature gate now false), owner can still DELETE already-staged file
	// via O(1) in-memory HasFile check without querying the database.
	h.accountRepo.mu.Lock()
	h.accountRepo.accounts[0].Extra = nil
	callsBeforeStagedDelete := h.accountRepo.listCandidatesCalls
	h.accountRepo.mu.Unlock()
	h.openAIGateway.InvalidateVideoOptInCache()

	wDel := httptest.NewRecorder()
	reqDel := httptest.NewRequest(http.MethodDelete, "/v1/files/"+fileID, nil)
	reqDel.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wDel, reqDel)
	require.Equal(t, http.StatusOK, wDel.Code, "%s", wDel.Body.String())
	require.True(t, gjson.GetBytes(wDel.Body.Bytes(), "deleted").Bool())

	h.accountRepo.mu.Lock()
	callsAfterStagedDelete := h.accountRepo.listCandidatesCalls
	h.accountRepo.mu.Unlock()
	require.Equal(t, callsBeforeStagedDelete, callsAfterStagedDelete, "HasFile must short-circuit before DB opt-in lookup")

	wUnknownDel := httptest.NewRecorder()
	reqUnknown := httptest.NewRequest(http.MethodDelete, "/v1/files/file-001122334455667788990000", nil)
	reqUnknown.Header.Set("Authorization", "Bearer sk-video-alice")
	h.router.ServeHTTP(wUnknownDel, reqUnknown)
	require.Equal(t, http.StatusNotFound, wUnknownDel.Code)
	require.Contains(t, wUnknownDel.Body.String(), "Files API is not enabled")
}

func TestGatewayVideoReadModerationBlocksExtractedFramesBeforeSecondTurn(t *testing.T) {
	var modImagesSeen int
	var mu sync.Mutex
	moderationServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte("data:image/")) {
			mu.Lock()
			modImagesSeen++
			mu.Unlock()
			_, _ = w.Write([]byte(`{"results":[{"category_scores":{"sexual":0.95}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"results":[{"category_scores":{"sexual":0.0}}]}`))
	}))
	defer moderationServer.Close()

	modCfg := &service.ContentModerationConfig{
		Enabled:      true,
		Mode:         service.ContentModerationModePreBlock,
		BaseURL:      moderationServer.URL,
		Model:        "omni-moderation-latest",
		APIKeys:      []string{"sk-mod-test"},
		SampleRate:   100,
		AllGroups:    true,
		BlockMessage: "提取视频帧命中图像审核阻断",
	}
	rawModCfg, err := json.Marshal(modCfg)
	require.NoError(t, err)
	modSvc := service.NewContentModerationService(
		&videoRouteSettingRepo{values: map[string]string{
			service.SettingKeyRiskControlEnabled:      "true",
			service.SettingKeyContentModerationConfig: string(rawModCfg),
		}},
		&videoRouteModerationRepo{},
		nil, nil, nil, nil, nil,
	)
	t.Cleanup(modSvc.Stop)

	acc := newOAuthVideoTestAccount(701, 1, nil)
	h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{acc}, videoRouteOptions{moderationSvc: modSvc})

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

	require.Equal(t, http.StatusForbidden, wResp.Code, "%s", wResp.Body.String())
	require.Contains(t, wResp.Body.String(), "提取视频帧命中图像审核阻断")

	mu.Lock()
	seen := modImagesSeen
	mu.Unlock()
	require.GreaterOrEqual(t, seen, 1, "extracted video frame must be sent to image moderation")

	// Verify Codex /responses was called only once (Turn 1), never reaching Turn 2 inference with the blocked frame.
	codexCalls := 0
	for _, call := range h.upstream.snapshot() {
		if strings.Contains(call.url, "/codex/responses") {
			codexCalls++
		}
	}
	require.Equal(t, 1, codexCalls, "Turn 2 Codex inference must not execute after frame moderation block")
}

func TestGatewayVideoReadFullMiddlewareChainStalledUploadTimeout(t *testing.T) {
	acc := newOAuthVideoTestAccount(801, 1, nil)
	h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{acc})
	h.openAIGateway.VideoStore().SetUploadTimeout(100 * time.Millisecond)

	srv := httptest.NewServer(h.router)
	defer srv.Close()

	pr, pw := io.Pipe()
	boundary := "stalledmiddlewareboundary"
	stopPipe := make(chan struct{})
	defer close(stopPipe)
	go func() {
		defer func() { _ = pw.Close() }()
		header := "--" + boundary + "\r\n" +
			"Content-Disposition: form-data; name=\"purpose\"\r\n\r\nuser_data\r\n" +
			"--" + boundary + "\r\n" +
			"Content-Disposition: form-data; name=\"file\"; filename=\"stalled.mp4\"\r\n" +
			"Content-Type: video/mp4\r\n\r\n"
		_, _ = pw.Write([]byte(header))
		<-stopPipe
	}()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/files", pr)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer sk-video-alice")
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)

	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}}
	start := time.Now()
	resp, err := client.Do(req)
	if err == nil {
		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.Equal(t, http.StatusRequestTimeout, resp.StatusCode, "%s", string(bodyBytes))
		require.Equal(t, "upload_timeout", gjson.GetBytes(bodyBytes, "error.code").String())
	}
	require.Less(t, time.Since(start), 2*time.Second, "stalled upload must terminate via forwarded SetReadDeadline")

	// Restore normal upload timeout and verify quota was refunded so a subsequent upload succeeds.
	h.openAIGateway.VideoStore().SetUploadTimeout(2 * time.Minute)
	wNext := httptest.NewRecorder()
	h.router.ServeHTTP(wNext, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
	require.Equal(t, http.StatusOK, wNext.Code, "%s", wNext.Body.String())
}

func TestGatewayVideoReadCompositeDeleteBypassDoesNotBreakCustomVoicesAndInflightReservation(t *testing.T) {
	t.Run("composite DELETE /v1/custom-voices/:voice_id still resolves model platform while DELETE /v1/files/:file_id bypasses", func(t *testing.T) {
		gid := int64(7100)
		apiKey := &service.APIKey{
			ID:      801,
			UserID:  901,
			Key:     "sk-video-alice",
			Status:  service.StatusActive,
			GroupID: &gid,
			Group:   &service.Group{ID: gid, Platform: service.PlatformComposite, Status: service.StatusActive},
		}
		injectKey := func(c *gin.Context) {
			c.Set(string(servermiddleware.ContextKeyAPIKey), apiKey)
			c.Next()
		}
		mw := compositeTargetPlatformMiddleware(service.NewCompositeRouteResolver(nil))

		var resolvedVoicePlatform string
		var resolvedVoiceOK bool
		var voiceBodyAfter []byte
		r := gin.New()
		r.Use(injectKey, mw)
		r.DELETE("/v1/custom-voices/:voice_id", func(c *gin.Context) {
			resolvedVoicePlatform, resolvedVoiceOK = service.ResolvedTargetPlatformFromContext(c.Request.Context())
			voiceBodyAfter, _ = io.ReadAll(c.Request.Body)
			c.Status(http.StatusNoContent)
		})
		r.DELETE("/v1/files/:file_id", func(c *gin.Context) {
			_, resolved := service.ResolvedTargetPlatformFromContext(c.Request.Context())
			require.False(t, resolved, "staged file DELETE must bypass composite model resolution")
			c.Status(http.StatusOK)
		})

		wVoice := httptest.NewRecorder()
		reqVoice := httptest.NewRequest(http.MethodDelete, "/v1/custom-voices/voice-123", strings.NewReader(`{"model":"grok-3"}`))
		reqVoice.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(wVoice, reqVoice)
		require.Equal(t, http.StatusNoContent, wVoice.Code)
		require.True(t, resolvedVoiceOK)
		require.Equal(t, service.PlatformGrok, resolvedVoicePlatform)
		require.JSONEq(t, `{"model":"grok-3"}`, string(voiceBodyAfter))

		// Staged file upload + DELETE still work in a full composite router without JSON body.
		oauthAccount := newOAuthVideoTestAccount(902, 1, nil)
		h := newVideoRouteHarness(t, true, service.PlatformComposite, []service.Account{oauthAccount})
		wUp := httptest.NewRecorder()
		h.router.ServeHTTP(wUp, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUp.Code, "%s", wUp.Body.String())
		fileID := gjson.GetBytes(wUp.Body.Bytes(), "id").String()

		wDel := httptest.NewRecorder()
		reqDel := httptest.NewRequest(http.MethodDelete, "/v1/files/"+fileID, nil)
		reqDel.Header.Set("Authorization", "Bearer sk-video-alice")
		h.router.ServeHTTP(wDel, reqDel)
		require.Equal(t, http.StatusOK, wDel.Code, "%s", wDel.Body.String())
	})

	t.Run("concurrent video_read requests reserve full multi-turn and frame budget in flight", func(t *testing.T) {
		acc := newOAuthVideoTestAccount(910, 1, nil)
		h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{acc})
		h.cfg.Billing.InflightReservation.Enabled = true
		h.cfg.Billing.InflightReservation.Mode = config.InflightReservationModeModel
		h.cfg.Billing.InflightReservation.DefaultMaxTokens = 8192
		h.cfg.Billing.InflightReservation.MaxInputTokens = 200000
		h.cfg.Billing.InflightReservation.MaxOutputTokens = 128000

		// Set user balance to $1.50: large enough for two ordinary single-turn text requests,
		// but smaller than two concurrent 5-turn + frame-budget video_read reservations (~$2.61 each on gpt-5.4).
		h.billingRaw.mu.Lock()
		h.billingRaw.hasBalance = true
		h.billingRaw.balance = 1.50
		h.billingRaw.mu.Unlock()
		h.apiKeyRepo.keys["sk-video-alice"].User.Balance = 1.50

		wUp := httptest.NewRecorder()
		h.router.ServeHTTP(wUp, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUp.Code)
		fileID := gjson.GetBytes(wUp.Body.Bytes(), "id").String()

		turn1Started := make(chan struct{})
		releaseTurn1 := make(chan struct{})
		var startedOnce sync.Once
		h.upstream.customReply = func(accountID int64, req *http.Request, _ []byte) *http.Response {
			if req.Method == http.MethodPost && strings.Contains(req.URL.String(), "/codex/responses") {
				startedOnce.Do(func() {
					close(turn1Started)
					<-releaseTurn1
				})
			}
			return nil
		}

		videoBody := fmt.Sprintf(`{
			"model": "gpt-5.4",
			"max_output_tokens": 1,
			"tools": [{"type": "video_read", "execution": "server"}],
			"input": [{"type": "message", "role": "user", "content": [
				{"type": "input_video_reference", "execution": "server", "file_id": %q},
				{"type": "input_text", "text": "Verify frames."}
			]}]
		}`, fileID)

		done1 := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			w1 := httptest.NewRecorder()
			req1 := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(videoBody))
			req1.Header.Set("Authorization", "Bearer sk-video-alice")
			req1.Header.Set("Content-Type", "application/json")
			h.router.ServeHTTP(w1, req1)
			done1 <- w1
		}()

		<-turn1Started
		h.billingRaw.mu.Lock()
		reserved := h.billingRaw.lastReserved
		h.billingRaw.mu.Unlock()
		require.Greater(t, reserved, 1.0, "video_read in-flight reservation must reserve multi-turn + frame budget, got %.4f", reserved)

		// Second concurrent video_read request must be rejected by the in-flight balance gate!
		w2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(videoBody))
		req2.Header.Set("Authorization", "Bearer sk-video-alice")
		req2.Header.Set("Content-Type", "application/json")
		h.router.ServeHTTP(w2, req2)
		require.Equal(t, http.StatusPaymentRequired, w2.Code, "second concurrent video_read should be rejected by multi-turn reservation: %s", w2.Body.String())
		require.Contains(t, w2.Body.String(), "insufficient balance")

		close(releaseTurn1)
		w1 := <-done1
		require.Equal(t, http.StatusOK, w1.Code, "%s", w1.Body.String())
	})

	t.Run("queued callers waiting on user concurrency do not exhaust shared video execution slots for other users", func(t *testing.T) {
		acc1 := newOAuthVideoTestAccount(920, 1, nil)
		acc2 := newOAuthVideoTestAccount(921, 2, nil)
		h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{acc1, acc2})

		// Alice has Concurrency = 1; Bob has Concurrency = 4.
		h.apiKeyRepo.mu.Lock()
		h.apiKeyRepo.keys["sk-video-alice"].User.Concurrency = 1
		h.apiKeyRepo.mu.Unlock()

		wUpAlice := httptest.NewRecorder()
		h.router.ServeHTTP(wUpAlice, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpAlice.Code)
		aliceFileID := gjson.GetBytes(wUpAlice.Body.Bytes(), "id").String()

		wUpBob := httptest.NewRecorder()
		h.router.ServeHTTP(wUpBob, buildMultipartMP4Request(t, "/v1/files", "sk-video-bob", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUpBob.Code)
		bobFileID := gjson.GetBytes(wUpBob.Body.Bytes(), "id").String()

		aliceStarted := make(chan struct{})
		releaseAlice := make(chan struct{})
		var aliceOnce sync.Once
		h.upstream.customReply = func(accountID int64, req *http.Request, body []byte) *http.Response {
			if req.Method == http.MethodPost && strings.Contains(req.URL.String(), "/codex/responses") {
				if strings.Contains(string(body), "Alice active.") {
					aliceOnce.Do(func() {
						close(aliceStarted)
						<-releaseAlice
					})
				}
				if !bytes.Contains(body, []byte("function_call_output")) {
					sse := "event: response.completed\n" +
						`data: {"type":"response.completed","response":{"id":"resp_q1","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"fc_1","type":"function_call","call_id":"call_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}],"usage":{"input_tokens":50,"output_tokens":10,"total_tokens":60}}}` + "\n\n"
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}
				}
				sse := "event: response.completed\n" +
					`data: {"type":"response.completed","response":{"id":"resp_q2","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"msg_1","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"verified"}]}],"usage":{"input_tokens":80,"output_tokens":15,"total_tokens":95}}}` + "\n\n"
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}
			}
			return nil
		}

		makeBody := func(fileID, prompt string) string {
			return fmt.Sprintf(`{
				"model": "gpt-5.4",
				"tools": [{"type": "video_read", "execution": "server"}],
				"input": [{"type": "message", "role": "user", "content": [
					{"type": "input_video_reference", "execution": "server", "file_id": %q},
					{"type": "input_text", "text": %q}
				]}]
			}`, fileID, prompt)
		}

		aliceActiveDone := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(makeBody(aliceFileID, "Verify frames. Alice active.")))
			req.Header.Set("Authorization", "Bearer sk-video-alice")
			req.Header.Set("Content-Type", "application/json")
			h.router.ServeHTTP(w, req)
			aliceActiveDone <- w
		}()
		<-aliceStarted
		require.Equal(t, 1, h.openAIGateway.VideoStore().ActiveReads())

		// Queue 8 more requests from Alice behind Alice's Concurrency=1 limit, and cancel them once Bob succeeds.
		const queuedCount = 8
		waitCh := make(chan struct{}, queuedCount)
		h.concurrencyRaw.mu.Lock()
		h.concurrencyRaw.onUserWait = func(userID int64) {
			if userID == 901 {
				select {
				case waitCh <- struct{}{}:
				default:
				}
			}
		}
		h.concurrencyRaw.mu.Unlock()

		cancelQueued, cancelFn := context.WithCancel(context.Background())
		var queuedWG sync.WaitGroup
		for range queuedCount {
			queuedWG.Add(1)
			go func() {
				defer queuedWG.Done()
				w := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(makeBody(aliceFileID, "Verify frames. Alice queued."))).WithContext(cancelQueued)
				req.Header.Set("Authorization", "Bearer sk-video-alice")
				req.Header.Set("Content-Type", "application/json")
				h.router.ServeHTTP(w, req)
			}()
		}
		for range queuedCount {
			<-waitCh
		}

		// None of Alice's 8 queued requests may hold a shared video execution slot.
		require.Equal(t, 1, h.openAIGateway.VideoStore().ActiveReads())

		// Unrelated user Bob must succeed (HTTP 200) instead of receiving 503.
		wBob := httptest.NewRecorder()
		reqBob := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(makeBody(bobFileID, "Verify frames. Bob independent.")))
		reqBob.Header.Set("Authorization", "Bearer sk-video-bob")
		reqBob.Header.Set("Content-Type", "application/json")
		h.router.ServeHTTP(wBob, reqBob)
		require.Equal(t, http.StatusOK, wBob.Code, "Bob must not receive 503 while Alice's requests wait on user concurrency: %s", wBob.Body.String())

		cancelFn()
		queuedWG.Wait()
		close(releaseAlice)
		wAlice := <-aliceActiveDone
		require.Equal(t, http.StatusOK, wAlice.Code, "%s", wAlice.Body.String())
		require.Zero(t, h.openAIGateway.VideoStore().ActiveReads())
	})

	t.Run("model protocol failure returns 502 upstream_error instead of 422 invalid_request_error", func(t *testing.T) {
		acc := newOAuthVideoTestAccount(930, 1, nil)
		h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{acc})

		wUp := httptest.NewRecorder()
		h.router.ServeHTTP(wUp, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
		require.Equal(t, http.StatusOK, wUp.Code)
		fileID := gjson.GetBytes(wUp.Body.Bytes(), "id").String()

		// Upstream model skips calling video_read on Round 1 and emits a text message directly.
		h.upstream.customReply = func(accountID int64, req *http.Request, _ []byte) *http.Response {
			if req.Method == http.MethodPost && strings.Contains(req.URL.String(), "/codex/responses") {
				sse := "event: response.completed\n" +
					`data: {"type":"response.completed","response":{"id":"resp_skip","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"msg_1","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"guessed without reading"}]}],"usage":{"input_tokens":50,"output_tokens":10,"total_tokens":60}}}` + "\n\n"
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}
			}
			return nil
		}

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(fmt.Sprintf(`{
			"model": "gpt-5.4",
			"tools": [{"type": "video_read", "execution": "server"}],
			"input": [{"type": "message", "role": "user", "content": [
				{"type": "input_video_reference", "execution": "server", "file_id": %q},
				{"type": "input_text", "text": "Verify frames."}
			]}]
		}`, fileID)))
		req.Header.Set("Authorization", "Bearer sk-video-alice")
		req.Header.Set("Content-Type", "application/json")
		h.router.ServeHTTP(w, req)
		require.Equal(t, http.StatusBadGateway, w.Code, "%s", w.Body.String())
		require.Equal(t, "upstream_error", gjson.GetBytes(w.Body.Bytes(), "error.type").String())
		require.Equal(t, "Video upstream request failed", gjson.GetBytes(w.Body.Bytes(), "error.message").String())
	})
}
func (*videoRouteRateRepo) GetByUserID(context.Context, int64) (map[int64]float64, error) {
	return nil, nil
}

func (c *videoRouteBillingCache) ReserveInflight(ctx context.Context, uid int64, token string, amount, balance float64, ttl time.Duration, _ int) (domain.InflightReservationResult, error) {
	ok, spent, err := c.ReserveInflightBalance(ctx, uid, token, amount, balance, ttl)
	return domain.InflightReservationResult{Allowed: ok, Inflight: spent}, err
}
func (c *videoRouteBillingCache) ReleaseInflight(ctx context.Context, uid int64, token string, _ time.Duration) error {
	return c.ReleaseInflightBalance(ctx, uid, token)
}

func TestClientVideoReadNativeResponses(t *testing.T) {
	for i, enabled := range []bool{false, true, true} {
		h := newVideoRouteHarness(t, enabled, service.PlatformOpenAI, []service.Account{
			newOAuthVideoTestAccount(801, 1, nil),
			{ID: 802, Name: "native", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 4, Priority: 2, GroupIDs: []int64{7100}, Credentials: map[string]any{"api_key": "sk-test"}, Extra: map[string]any{"openai_responses_supported": true}},
		})
		if i == 2 {
			h.cfg.Gateway.CodexVideoReadStagingDisabled = true
			h.accountRepo.accounts[0].Extra = map[string]any{"codex_video_read_bridge": true}
			w := httptest.NewRecorder()
			h.router.ServeHTTP(w, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", routeTestMP4Bytes()))
			require.Equal(t, http.StatusNotFound, w.Code)
		}
		h.upstream.customReply = func(_ int64, req *http.Request, body []byte) *http.Response {
			answer := `{"id":"resp_client","status":"completed","model":"gpt-6.3-astra","output":[{"type":"video_read_call","execution":"client","call_id":"call_1","compression":0.05,"video_id":"clip"}],"usage":{"input_tokens":20,"output_tokens":10}}`
			ct := "application/json"
			if gjson.GetBytes(body, "stream").Bool() {
				ct = "text/event-stream"
				answer = "data: {\"type\":\"response.completed\",\"response\":" + answer + "}\n\n"
			}
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{ct}}, Body: io.NopCloser(strings.NewReader(answer))}
		}
		for _, stream := range []bool{false, true} {
			body := fmt.Sprintf(`{"model":"gpt-6.3-astra","stream":%t,"store":false,"include":["reasoning.encrypted_content"],"tools":[{"type":"video_read","execution":"client"}],"input":[{"role":"user","content":[{"type":"input_video_reference","execution":"client","video_id":"clip"},{"type":"input_text","text":"read clip"}]},{"type":"video_metadata_call_output","execution":"client","call_id":"meta","output":{"duration_seconds":2}},{"type":"video_read_call","call_id":"call_0","execution":"client","compression":0.05},{"type":"video_read_call_output","execution":"client","call_id":"call_0","status":"completed","output":{"frames":[{"timestamp_seconds":0,"image_url":"data:image/png;base64,AAAA"}],"audio":{"start_seconds":0,"audio_url":"data:audio/wav;base64,AAAA"}}}]}`, stream)
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer sk-video-alice")
			req.Header.Set("Content-Type", "application/json")
			h.router.ServeHTTP(w, req)
			require.Equal(t, 200, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), "video_read_call")
			calls := h.upstream.snapshot()
			sent := calls[len(calls)-1]
			require.Equal(t, int64(802), sent.accountID)
			require.Equal(t, "https://api.openai.com/v1/responses", sent.url)
			require.JSONEq(t, gjson.Get(body, "input").Raw, gjson.GetBytes(sent.body, "input").Raw)
			require.JSONEq(t, gjson.Get(body, "tools").Raw, gjson.GetBytes(sent.body, "tools").Raw)
		}
		require.Len(t, h.upstream.snapshot(), 2)
		require.Zero(t, h.accountRepo.listCandidatesCalls)
		require.Zero(t, h.openAIGateway.VideoStore().ActiveReads())
	}
}
