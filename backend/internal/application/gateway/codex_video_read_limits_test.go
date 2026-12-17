package gateway

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCodexVideoReadBridgeRound5Regressions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const stagedFileID = "file-001122334455667788995501"
	videoBytes := testVideoMP4Bytes()

	t.Run("honors configured zero stream_data_interval_timeout to disable idle timeout", func(t *testing.T) {
		require.Equal(t, openaivideo.DefaultIdleReadTimeout, resolveOpenAIVideoStreamIdleTimeout(nil))
		cfgZero := &config.Config{}
		cfgZero.Gateway.StreamDataIntervalTimeout = 0
		require.Zero(t, resolveOpenAIVideoStreamIdleTimeout(cfgZero))
		cfgCustom := &config.Config{}
		cfgCustom.Gateway.StreamDataIntervalTimeout = 45
		require.Equal(t, 45*time.Second, resolveOpenAIVideoStreamIdleTimeout(cfgCustom))
	})

	t.Run("restores public client model even when unmapped client and upstream models match", func(t *testing.T) {
		const remoteFileID = "file_remote_r5_model"
		codexTurns := 0
		upstream := &scriptedVideoUpstream{
			handler: func(req *http.Request, body []byte, _ int) (*http.Response, error) {
				switch {
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`))}, nil
				case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
					return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`))}, nil
				case req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp":
					if req.Method == http.MethodDelete {
						return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					}
					switch gjson.GetBytes(body, "method").String() {
					case "initialize":
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}, "Mcp-Session-Id": []string{"sess-r5-m"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`))}, nil
					case "notifications/initialized":
						return &http.Response{StatusCode: http.StatusAccepted, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					default:
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"image","mimeType":"image/png","data":"` + testVideoFrameBase64 + `"}]}}`))}, nil
					}
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					codexTurns++
					if codexTurns == 1 {
						sse := "event: response.completed\n" +
							`data: {"type":"response.completed","response":{"id":"resp_m1","object":"response","status":"completed","model":"gpt-5.4-2026-03-05","output":[{"id":"fc_1","type":"function_call","status":"completed","call_id":"call_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}],"usage":{"input_tokens":80,"output_tokens":10,"total_tokens":90}}}` + "\n\n"
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
					}
					sse := "event: response.completed\n" +
						`data: {"type":"response.completed","response":{"id":"resp_m2","object":"response","status":"completed","model":"gpt-5.4-2026-03-05","parallel_tool_calls":false,"tool_choice":"none","output":[{"id":"msg_1","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"answer"}]}],"usage":{"input_tokens":120,"output_tokens":15,"total_tokens":135}}}` + "\n\n"
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
				default:
					return nil, errors.New("unexpected request: " + req.Method + " " + req.URL.String())
				}
			},
		}
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		cfg.Security.URLAllowlist.AllowInsecureHTTP = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}

		reqBody := testHostedVideoRequestJSON("gpt-5.4", stagedFileID)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		ctx := openaivideo.WithClientModel(openaivideo.WithFile(context.Background(), stagedFileID, videoBytes), "gpt-5.4")
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody)).WithContext(ctx)

		res, err := svc.Forward(ctx, c, newOAuthVideoAccount(1, nil), reqBody)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "gpt-5.4", gjson.GetBytes(rec.Body.Bytes(), "model").String(), "response body must restore public model name")
		require.Equal(t, "gpt-5.4-2026-03-05", res.UpstreamResponseModel, "internal telemetry retains upstream reported snapshot model")
		require.True(t, gjson.GetBytes(rec.Body.Bytes(), "parallel_tool_calls").Bool())
		require.Equal(t, "auto", gjson.GetBytes(rec.Body.Bytes(), "tool_choice").String())
	})

	t.Run("forward preserves turn 1 priority tier when turn 2 fails at flex without usage", func(t *testing.T) {
		const remoteFileID = "file_remote_r5_tier"
		codexTurns := 0
		upstream := &scriptedVideoUpstream{
			handler: func(req *http.Request, body []byte, _ int) (*http.Response, error) {
				switch {
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`))}, nil
				case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
					return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`))}, nil
				case req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp":
					if req.Method == http.MethodDelete {
						return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					}
					switch gjson.GetBytes(body, "method").String() {
					case "initialize":
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}, "Mcp-Session-Id": []string{"sess-r5-t"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`))}, nil
					case "notifications/initialized":
						return &http.Response{StatusCode: http.StatusAccepted, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					default:
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"image","mimeType":"image/png","data":"` + testVideoFrameBase64 + `"}]}}`))}, nil
					}
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					codexTurns++
					if codexTurns == 1 {
						sse := "event: response.completed\n" +
							`data: {"type":"response.completed","response":{"id":"resp_t1","object":"response","status":"completed","model":"gpt-5.4","service_tier":"priority","output":[{"id":"fc_1","type":"function_call","status":"completed","call_id":"call_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}],"usage":{"input_tokens":500,"output_tokens":100,"total_tokens":600}}}` + "\n\n"
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
					}
					sseFail := "event: response.cancelled\n" +
						`data: {"type":"response.cancelled","response":{"id":"resp_t2_cancel","object":"response","status":"cancelled","model":"gpt-5.4-other","service_tier":"flex"}}` + "\n\n"
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sseFail))}, nil
				default:
					return nil, errors.New("unexpected request: " + req.Method + " " + req.URL.String())
				}
			},
		}
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		cfg.Security.URLAllowlist.AllowInsecureHTTP = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}

		reqBody := bytes.Replace(testHostedVideoRequestJSON("gpt-5.4", stagedFileID), []byte(`"model": "gpt-5.4"`), []byte(`"model": "gpt-5.4", "service_tier": "priority"`), 1)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		ctx := openaivideo.WithFile(context.Background(), stagedFileID, videoBytes)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody)).WithContext(ctx)

		partialRes, err := svc.Forward(ctx, c, newOAuthVideoAccount(1, nil), reqBody)
		require.Error(t, err)
		require.NotNil(t, partialRes)
		require.Len(t, partialRes.TurnUsages, 1)
		require.Equal(t, "priority", *partialRes.TurnUsages[0].ServiceTier)
		require.Equal(t, "priority", *partialRes.ServiceTier, "usage-less cancelled turn 2 must not overwrite request-level observed tier")
		require.Equal(t, "gpt-5.4", partialRes.UpstreamResponseModel)
		require.False(t, partialRes.UpstreamResponseModelConflict)
	})

	t.Run("multi-turn reservation accounts for priority tier, long-context ladder, and small single-turn MaxInputTokens", func(t *testing.T) {
		usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		userRepo := &openAIRecordUsageUserRepoStub{}
		subRepo := &openAIRecordUsageSubRepoStub{}
		svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
		svc.resolver = appbilling.NewModelPricingResolver(nil, videoTestBillingEngine(t, svc))
		svc.cfg.Billing.InflightReservation.Enabled = true
		svc.cfg.Billing.InflightReservation.DefaultMaxTokens = 8192
		svc.cfg.Billing.InflightReservation.MaxInputTokens = 16000
		svc.cfg.Billing.InflightReservation.MaxOutputTokens = 128000

		gid := int64(755)
		apiKey := &domain.APIKey{
			ID:      1,
			GroupID: &gid,
			Group:   &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, RateMultiplier: 1.0},
			User:    &domain.User{ID: 2, Balance: 100},
		}

		stdEst, ok := svc.EstimateInflightReservation(context.Background(), apiKey, appbilling.InflightEstimateRequest{
			Model:              "gpt-5.4",
			BodyBytes:          1024,
			Kind:               appbilling.InflightEstimateToken,
			Turns:              openaivideo.MaxInferenceTurns,
			ExtraTurnBodyBytes: openaivideo.DefaultMaxTurnFrameBytes,
		})
		require.True(t, ok)
		require.Greater(t, stdEst, 2.0, "small single-turn MaxInputTokens must not crush multi-turn 16 MiB frame budget")

		prioEst, ok := svc.EstimateInflightReservation(context.Background(), apiKey, appbilling.InflightEstimateRequest{
			Model:              "gpt-5.4",
			BodyBytes:          1024,
			Kind:               appbilling.InflightEstimateToken,
			Turns:              openaivideo.MaxInferenceTurns,
			ExtraTurnBodyBytes: openaivideo.DefaultMaxTurnFrameBytes,
			ServiceTier:        "priority",
		})
		require.True(t, ok)
		require.InDelta(t, stdEst*2, prioEst, 1e-6, "priority video_read reservation must include 2x priority tier pricing")

		forcedFastKey := &domain.APIKey{
			ID:      2,
			GroupID: &gid,
			Group:   &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, RateMultiplier: 1.0, ForceOpenAIFast: true, LongContextPricingEnabled: true},
			User:    &domain.User{ID: 2, Balance: 100},
		}
		forcedFastEst, ok := svc.EstimateInflightReservation(context.Background(), forcedFastKey, appbilling.InflightEstimateRequest{
			Model:              "gpt-5.4",
			BodyBytes:          1024,
			Kind:               appbilling.InflightEstimateToken,
			Turns:              openaivideo.MaxInferenceTurns,
			ExtraTurnBodyBytes: openaivideo.DefaultMaxTurnFrameBytes,
		})
		require.True(t, ok)
		require.InDelta(t, prioEst, forcedFastEst, 1e-6, "group ForceOpenAIFast must reserve 2x priority tier")

		// Large 100k-token prompt (MaxInputTokens raised to 200k) + 200k frame budget crosses >272k long-context ladder.
		svc.cfg.Billing.InflightReservation.MaxInputTokens = 200000
		longCtxEst, ok := svc.EstimateInflightReservation(context.Background(), forcedFastKey, appbilling.InflightEstimateRequest{
			Model:              "gpt-5.4",
			BodyBytes:          400000, // 100,000 base input tokens + 200,000 frame budget > 272,000
			Kind:               appbilling.InflightEstimateToken,
			Turns:              openaivideo.MaxInferenceTurns,
			ExtraTurnBodyBytes: openaivideo.DefaultMaxTurnFrameBytes,
		})
		require.True(t, ok)
		require.Greater(t, longCtxEst, forcedFastEst*2, "crossing 272k tokens on follow-up turns must trigger long-context reservation ladder")
	})

	t.Run("legacy selectAccountForModelWithExclusions attaches video scheduling context and skips ineligible accounts", func(t *testing.T) {
		gid := int64(756)
		accUnconfigured := *newOAuthVideoAccount(1, nil)
		accUnconfigured.Priority = 1
		accUnconfigured.GroupIDs = []int64{gid}

		accSpark := *newOAuthVideoAccount(2, map[string]any{"codex_video_read_bridge": true})
		accSpark.Priority = 2
		accSpark.GroupIDs = []int64{gid}
		accSpark.Credentials["model_mapping"] = map[string]any{"gpt-5.4": "gpt-5.3-codex-spark"}

		accOptIn := *newOAuthVideoAccount(3, map[string]any{"codex_video_read_bridge": true})
		accOptIn.Priority = 3
		accOptIn.GroupIDs = []int64{gid}

		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = false
		svc := &OpenAIGatewayService{
			cfg:         cfg,
			accountRepo: &videoBridgeTestAccountRepo{accounts: []domain.Account{accUnconfigured, accSpark, accOptIn}},
		}
		selected, err := svc.InternalSelectAccountForModelWithExclusions(
			context.Background(), &gid, domain.PlatformOpenAI, "", "gpt-5.4", nil, false, 0, domain.OpenAIEndpointCapabilityCodexVideoRead, false,
		)
		require.NoError(t, err)
		require.NotNil(t, selected)
		require.Equal(t, int64(3), selected.ID, "legacy selection entrypoint must skip both unconfigured and Spark-mapped accounts")
	})

	t.Run("round 6: time-pricing PricingAt reservation, retained outgoing buffer lease, coalesced opt-in cache, and zero-copy/leased SSE reader", func(t *testing.T) {
		// 1. Multi-turn estimate honors frozen PricingAt for channel time-pricing multipliers.
		gid := int64(766)
		inPrice := 2.5e-6
		outPrice := 15e-6
		chRepo := &videoBridgeTestChannelRepo{
			channels: []domain.Channel{{
				ID:       1,
				Status:   domain.StatusActive,
				GroupIDs: []int64{gid},
				ModelPricing: []domain.ChannelModelPricing{{
					Platform:    domain.PlatformOpenAI,
					Models:      []string{"gpt-5.4"},
					BillingMode: domain.BillingModeToken,
					InputPrice:  &inPrice,
					OutputPrice: &outPrice,
					TimePricing: &domain.ChannelTimePricing{
						Timezone: "UTC",
						Periods: []domain.ChannelTimePricingPeriod{{
							StartTime:  "10:00",
							EndTime:    "12:00",
							Multiplier: 2.5,
						}},
					},
				}},
			}},
			platforms: map[int64]string{gid: domain.PlatformOpenAI},
		}
		usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
		svc.channelService = routing.NewChannelService(chRepo, nil, nil, nil)
		svc.resolver = appbilling.NewModelPricingResolver(svc.channelService, videoTestBillingEngine(t, svc))
		svc.cfg.Billing.InflightReservation.Enabled = true
		svc.cfg.Billing.InflightReservation.DefaultMaxTokens = 8192

		apiKey := &domain.APIKey{
			ID:      1,
			GroupID: &gid,
			Group:   &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, RateMultiplier: 1.0},
			User:    &domain.User{ID: 2, Balance: 100},
		}
		estReq := appbilling.InflightEstimateRequest{
			Model:              "gpt-5.4",
			BodyBytes:          1024,
			Kind:               appbilling.InflightEstimateToken,
			Turns:              openaivideo.MaxInferenceTurns,
			ExtraTurnBodyBytes: openaivideo.DefaultMaxTurnFrameBytes,
		}
		offPeakCtx := context.WithValue(context.Background(), domain.TokenRequestPricingAtCtxKey{}, time.Date(2026, 8, 17, 8, 0, 0, 0, time.UTC))
		peakCtx := context.WithValue(context.Background(), domain.TokenRequestPricingAtCtxKey{}, time.Date(2026, 8, 17, 11, 0, 0, 0, time.UTC))

		offPeakEst, ok := svc.EstimateInflightReservation(offPeakCtx, apiKey, estReq)
		require.True(t, ok)
		peakEst, ok := svc.EstimateInflightReservation(peakCtx, apiKey, estReq)
		require.True(t, ok)
		require.InDelta(t, offPeakEst*2.5, peakEst, 1e-6, "multi-turn reservation must apply channel TimePricing at frozen PricingAt")

		// Single-turn requests must also honor channel TimePricing at frozen PricingAt.
		singleReq := appbilling.InflightEstimateRequest{Model: "gpt-5.4", BodyBytes: 1024, Kind: appbilling.InflightEstimateToken}
		singleOff, ok := svc.EstimateInflightReservation(offPeakCtx, apiKey, singleReq)
		require.True(t, ok)
		singlePeak, ok := svc.EstimateInflightReservation(peakCtx, apiKey, singleReq)
		require.True(t, ok)
		require.InDelta(t, singleOff*2.5, singlePeak, 1e-6, "single-turn reservation must also apply channel TimePricing at frozen PricingAt")

		// 2. openAIVideoGroupOptInCache coalesces concurrent misses for the same key.
		var cache openAIVideoGroupOptInCache
		var loaderCalls atomic.Int32
		startGate := make(chan struct{})
		releaseLoader := make(chan struct{})
		var loaderEntered sync.Once
		key := openAIVideoOptInCacheKey{groupID: gid, hasGroup: true}

		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-startGate
				got := cache.getOrLoad(key, func() (bool, bool) {
					loaderCalls.Add(1)
					loaderEntered.Do(func() {})
					<-releaseLoader
					return true, true
				})
				require.True(t, got)
			}()
		}
		close(startGate)
		time.Sleep(20 * time.Millisecond)
		close(releaseLoader)
		wg.Wait()
		require.Equal(t, int32(1), loaderCalls.Load(), "concurrent cache misses must share one loader execution")

		// 3. Multi-line SSE terminal event reserves join buffer against WorkingLease and O(N) newline scan completes cleanly.
		store := openaivideo.NewStore()
		lease := store.NewWorkingLease()
		defer lease.ReleaseAll()
		multiLineSSE := "event: response.completed\n" +
			"data: {\n" +
			`data: "type":"response.completed","response":{"id":"r_ml","status":"completed"}` + "\n" +
			"data: }\n\n"
		rawRead, errRead := readOpenAIVideoTurnResponseBody(strings.NewReader(multiLineSSE), true, 1<<20, lease)
		require.NoError(t, errRead)
		require.Equal(t, multiLineSSE, string(rawRead))

		// 4. Outgoing preparedBody reservation stays charged while response body is being consumed.
		const remoteFileID = "file_remote_r6_hold"
		var usedDuringRespRead atomic.Int64
		codexTurns := 0
		holdStore := openaivideo.NewStore()
		holdLease, errLease := holdStore.AcquireWorkingLease()
		require.NoError(t, errLease)
		defer holdLease.ReleaseAll()

		upstream := &scriptedVideoUpstream{
			handler: func(req *http.Request, body []byte, _ int) (*http.Response, error) {
				switch {
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`))}, nil
				case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
					return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`))}, nil
				case req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp":
					if req.Method == http.MethodDelete {
						return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					}
					switch gjson.GetBytes(body, "method").String() {
					case "initialize":
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}, "Mcp-Session-Id": []string{"sess-r6"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`))}, nil
					case "notifications/initialized":
						return &http.Response{StatusCode: http.StatusAccepted, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					default:
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"image","mimeType":"image/png","data":"` + testVideoFrameBase64 + `"}]}}`))}, nil
					}
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					codexTurns++
					preparedLen := int64(len(body))
					var sse string
					if codexTurns == 1 {
						sse = "event: response.completed\n" +
							`data: {"type":"response.completed","response":{"id":"resp_h1","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"fc_1","type":"function_call","status":"completed","call_id":"call_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}],"usage":{"input_tokens":50,"output_tokens":10,"total_tokens":60}}}` + "\n\n"
					} else {
						sse = "event: response.completed\n" +
							`data: {"type":"response.completed","response":{"id":"resp_h2","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"msg_1","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":70,"output_tokens":10,"total_tokens":80}}}` + "\n\n"
					}
					pr, pw := io.Pipe()
					go func() {
						prefix := "event: response.completed\n"
						_, _ = pw.Write([]byte(prefix))
						used := holdStore.WorkingUsed()
						if used >= preparedLen+32*1024 {
							usedDuringRespRead.Store(used)
						}
						_, _ = pw.Write([]byte(strings.TrimPrefix(sse, prefix)))
						_ = pw.Close()
					}()
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: pr}, nil
				default:
					return nil, errors.New("unexpected request")
				}
			},
		}
		cfgHold := &config.Config{}
		cfgHold.Gateway.CodexVideoReadBridgeEnabled = true
		cfgHold.Security.URLAllowlist.AllowInsecureHTTP = true
		svcHold := &OpenAIGatewayService{cfg: cfgHold, httpUpstream: upstream}
		reqBody := testHostedVideoRequestJSON("gpt-5.4", stagedFileID)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		ctx := openaivideo.WithWorkingLease(openaivideo.WithFile(context.Background(), stagedFileID, videoBytes), holdLease)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody)).WithContext(ctx)

		_, errHold := svcHold.Forward(ctx, c, newOAuthVideoAccount(1, nil), reqBody)
		require.NoError(t, errHold)
		require.Greater(t, usedDuringRespRead.Load(), int64(0), "preparedBody must remain charged in WorkingLease while response stream is consumed")
	})
}

func TestCodexVideoReadBridgeExplicitNilAndAdminCacheInvalidation(t *testing.T) {
	t.Run("explicit top-level nil does not fall through to nested legacy openai override", func(t *testing.T) {
		acc := &domain.Account{
			Platform: domain.PlatformOpenAI,
			Type:     domain.AccountTypeOAuth,
			Extra: map[string]any{
				domain.CodexVideoReadBridgeExtraKey: nil,
				domain.PlatformOpenAI: map[string]any{
					domain.CodexVideoReadBridgeExtraKey: true,
				},
			},
		}
		require.Nil(t, acc.CodexVideoReadBridgeOverride())
	})

	t.Run("explicit invalidation clears the cached negative result", func(t *testing.T) {
		ctx := context.Background()
		groupID := int64(909)
		apiKey := &domain.APIKey{
			ID:      1,
			GroupID: &groupID,
			Group:   &domain.Group{ID: groupID, Platform: domain.PlatformOpenAI},
		}
		repo := &videoBridgeTestAccountRepo{
			accounts: []domain.Account{{
				ID:          1,
				Platform:    domain.PlatformOpenAI,
				Type:        domain.AccountTypeOAuth,
				Status:      domain.StatusActive,
				Schedulable: true,
				GroupIDs:    []int64{groupID},
				Credentials: map[string]any{"access_token": "tok", "chatgpt_account_id": "acct_1"},
			}},
		}
		gwSvc := &OpenAIGatewayService{
			cfg:         &config.Config{},
			accountRepo: repo,
		}
		require.False(t, gwSvc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, apiKey))

		// Simulate account toggle enabled in DB while 5s negative cache entry is still fresh.
		repo.accounts[0].Extra = map[string]any{domain.CodexVideoReadBridgeExtraKey: true}
		require.False(t, gwSvc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, apiKey), "cached negative result before invalidation")

		gwSvc.InvalidateVideoOptInCache()

		require.True(t, gwSvc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, apiKey), "invalidation must immediately expose account opt-in")
	})
}
