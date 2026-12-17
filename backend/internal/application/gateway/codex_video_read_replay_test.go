package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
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

func TestCodexVideoReadBridgeRound3Regressions(t *testing.T) {
	t.Run("multi-turn and frame budget inflight estimate exceeds single-turn estimate", func(t *testing.T) {
		usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		userRepo := &openAIRecordUsageUserRepoStub{}
		subRepo := &openAIRecordUsageSubRepoStub{}
		svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
		svc.resolver = appbilling.NewModelPricingResolver(nil, videoTestBillingEngine(t, svc))
		svc.cfg.Billing.InflightReservation.Enabled = true
		svc.cfg.Billing.InflightReservation.DefaultMaxTokens = 8192
		svc.cfg.Billing.InflightReservation.MaxInputTokens = 200000
		svc.cfg.Billing.InflightReservation.MaxOutputTokens = 128000

		gid := int64(710)
		apiKey := &domain.APIKey{
			ID:      1,
			GroupID: &gid,
			Group:   &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, RateMultiplier: 1.0},
			User:    &domain.User{ID: 2, Balance: 50},
		}

		singleEst, ok := svc.EstimateInflightReservation(context.Background(), apiKey, appbilling.InflightEstimateRequest{
			Model:     "gpt-5.4",
			BodyBytes: 1024,
			Kind:      appbilling.InflightEstimateToken,
		})
		require.True(t, ok)

		videoEst, ok := svc.EstimateInflightReservation(context.Background(), apiKey, appbilling.InflightEstimateRequest{
			Model:              "gpt-5.4",
			BodyBytes:          1024,
			Kind:               appbilling.InflightEstimateToken,
			Turns:              openaivideo.MaxInferenceTurns,
			ExtraTurnBodyBytes: openaivideo.DefaultMaxTurnFrameBytes,
		})
		require.True(t, ok)
		require.Greater(t, videoEst, singleEst*5, "multi-turn + frame budget reservation must account for 5 turns and extracted frames")

		// Uncapped MaxInputTokens==0 / MaxOutputTokens==0 must neither inflate 16 MiB base64 into 16.86M tokens
		// nor overflow signed int when a huge MaxTokens value is supplied.
		svc.cfg.Billing.InflightReservation.MaxInputTokens = 0
		svc.cfg.Billing.InflightReservation.MaxOutputTokens = 0
		uncappedEst, ok := svc.EstimateInflightReservation(context.Background(), apiKey, appbilling.InflightEstimateRequest{
			Model:              "gpt-5.4",
			BodyBytes:          1024,
			Kind:               appbilling.InflightEstimateToken,
			Turns:              openaivideo.MaxInferenceTurns,
			ExtraTurnBodyBytes: openaivideo.DefaultMaxTurnFrameBytes,
		})
		require.True(t, ok)
		require.InDelta(t, videoEst, uncappedEst, 1e-9, "MaxInputTokens==0 must cap synthesized follow-up frame turns to default multi-turn input cap")

		overflowEst, ok := svc.EstimateInflightReservation(context.Background(), apiKey, appbilling.InflightEstimateRequest{
			Model:              "gpt-5.4",
			BodyBytes:          1024,
			MaxTokens:          1 << 61,
			Kind:               appbilling.InflightEstimateToken,
			Turns:              openaivideo.MaxInferenceTurns,
			ExtraTurnBodyBytes: openaivideo.DefaultMaxTurnFrameBytes,
		})
		require.True(t, ok)
		require.Greater(t, overflowEst, uncappedEst, "huge MaxTokens must saturate rather than overflowing turnBody negative")
	})

	t.Run("strips inbound Responses-Lite and X-Codex-Turn-State headers from internal stateless turns", func(t *testing.T) {
		const stagedFileID = "file-00112233445566778899aaad"
		const remoteFileID = "file_remote_strip_lite"
		videoBytes := testVideoMP4Bytes()

		var sawLiteHeader atomic.Bool
		var sawTurnStateHeader atomic.Bool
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
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}, "Mcp-Session-Id": []string{"sess-lite"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`))}, nil
					case "notifications/initialized":
						return &http.Response{StatusCode: http.StatusAccepted, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					default:
						raw, _ := json.Marshal(map[string]any{
							"jsonrpc": "2.0",
							"id":      1,
							"result":  map[string]any{"isError": false, "content": []map[string]any{{"type": "image", "mimeType": "image/png", "data": testVideoFrameBase64}}},
						})
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(raw))}, nil
					}
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					if req.Header.Get(gatewayprotocol.ResponsesLiteHeader) != "" {
						sawLiteHeader.Store(true)
					}
					if req.Header.Get("X-Codex-Turn-State") != "" {
						sawTurnStateHeader.Store(true)
					}
					codexTurns++
					if codexTurns == 1 {
						sse := "event: response.completed\n" +
							`data: {"type":"response.completed","response":{"id":"resp_t1","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"fc_1","type":"function_call","call_id":"call_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}],"usage":{"input_tokens":50,"output_tokens":10,"total_tokens":60}}}` + "\n\n"
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
					}
					sse := "event: response.completed\n" +
						`data: {"type":"response.completed","response":{"id":"resp_t2","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"msg_2","type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}],"usage":{"input_tokens":80,"output_tokens":12,"total_tokens":92}}}` + "\n\n"
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
				}
				return nil, errors.New("unexpected request")
			},
		}

		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		reqBody := testHostedVideoRequestJSON("gpt-5.4", stagedFileID)
		ctx := openaivideo.WithFile(context.Background(), stagedFileID, videoBytes)
		httpReq := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody)).WithContext(ctx)
		httpReq.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")
		httpReq.Header.Set("X-Codex-Turn-State", "ts_stale_inbound")
		c.Request = httpReq

		res, err := svc.Forward(ctx, c, newOAuthVideoAccount(1, nil), reqBody)
		require.NoError(t, err)
		require.NotNil(t, res)
		require.Equal(t, http.StatusOK, rec.Code)
		require.False(t, sawLiteHeader.Load(), "inbound Responses-Lite header must be stripped on internal video_read turns")
		require.False(t, sawTurnStateHeader.Load(), "inbound X-Codex-Turn-State header must be stripped on internal video_read turns")
	})

	t.Run("empty completed response after video_read fails closed while preserving prior-turn usage", func(t *testing.T) {
		const stagedFileID = "file-00112233445566778899aaab"
		const remoteFileID = "file_remote_empty_turn2"
		videoBytes := testVideoMP4Bytes()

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
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}, "Mcp-Session-Id": []string{"sess-empty"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`))}, nil
					case "notifications/initialized":
						return &http.Response{StatusCode: http.StatusAccepted, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					default:
						raw, _ := json.Marshal(map[string]any{
							"jsonrpc": "2.0",
							"id":      1,
							"result": map[string]any{
								"isError": false,
								"content": []map[string]any{
									{"type": "image", "mimeType": "image/png", "data": testVideoFrameBase64},
								},
							},
						})
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(raw))}, nil
					}
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					codexTurns++
					if codexTurns == 1 {
						sse := "event: response.completed\n" +
							`data: {"type":"response.completed","response":{"id":"resp_t1","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"fc_1","type":"function_call","call_id":"call_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}],"usage":{"input_tokens":120,"output_tokens":15,"total_tokens":135}}}` + "\n\n"
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
					}
					// Empty completed response with no output items and no usage.
					sse := "event: response.completed\n" +
						`data: {"type":"response.completed","response":{"id":"resp_t2_empty","object":"response","status":"completed","model":"gpt-5.4","output":[]}}` + "\n\n"
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
				}
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL.String())
				return nil, nil
			},
		}

		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		reqBody := testHostedVideoRequestJSON("gpt-5.4", stagedFileID)
		ctx := openaivideo.WithFile(context.Background(), stagedFileID, videoBytes)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody)).WithContext(ctx)

		partialRes, err := svc.Forward(ctx, c, newOAuthVideoAccount(1, nil), reqBody)
		require.Error(t, err)
		require.Equal(t, http.StatusBadGateway, rec.Code, "%s", rec.Body.String())
		require.NotNil(t, partialRes, "prior-turn usage must be preserved on empty Turn 2 failure")
		require.Equal(t, 120, partialRes.Usage.InputTokens)
		require.Equal(t, 15, partialRes.Usage.OutputTokens)
		require.Len(t, partialRes.TurnUsages, 1)
	})

	t.Run("mid-turn client disconnect drains dispatched inference usage and stops subsequent rounds", func(t *testing.T) {
		const stagedFileID = "file-00112233445566778899aaac"
		const remoteFileID = "file_remote_disconnect_drain"
		videoBytes := testVideoMP4Bytes()

		clientCtx, cancelClient := context.WithCancel(context.Background())
		defer cancelClient()

		var mcpCalls atomic.Int32
		var codexCalls atomic.Int32
		upstream := &scriptedVideoUpstream{
			handler: func(req *http.Request, _ []byte, _ int) (*http.Response, error) {
				switch {
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`))}, nil
				case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
					return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`))}, nil
				case req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp":
					mcpCalls.Add(1)
					return nil, errors.New("MCP frame read must not start after client disconnected during Turn 1")
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					codexCalls.Add(1)
					pr, pw := io.Pipe()
					go func() {
						defer func() { _ = pw.Close() }()
						_, _ = pw.Write([]byte("event: response.created\ndata: {\"type\":\"response.created\"}\n\n"))
						// Client disconnects mid-stream before response.completed arrives!
						cancelClient()
						time.Sleep(15 * time.Millisecond)
						if req.Context().Err() != nil {
							return
						}
						sse := "event: response.completed\n" +
							`data: {"type":"response.completed","response":{"id":"resp_drained","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"fc_1","type":"function_call","call_id":"call_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}],"usage":{"input_tokens":210,"output_tokens":25,"total_tokens":235}}}` + "\n\n"
						_, _ = pw.Write([]byte(sse))
					}()
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
						Body:       pr,
					}, nil
				}
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL.String())
				return nil, nil
			},
		}

		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		cfg.Gateway.StreamDataIntervalTimeout = 2
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		reqBody := testHostedVideoRequestJSON("gpt-5.4", stagedFileID)
		ctx := openaivideo.WithFile(clientCtx, stagedFileID, videoBytes)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody)).WithContext(ctx)

		partialRes, err := svc.Forward(ctx, c, newOAuthVideoAccount(1, nil), reqBody)
		require.ErrorIs(t, err, context.Canceled)
		require.NotNil(t, partialRes, "dispatched Turn 1 usage must be drained and billed after mid-turn disconnect")
		require.True(t, partialRes.ClientDisconnect)
		require.Equal(t, 210, partialRes.Usage.InputTokens)
		require.Equal(t, 25, partialRes.Usage.OutputTokens)
		require.Len(t, partialRes.TurnUsages, 1)
		require.Equal(t, int32(1), codexCalls.Load())
		require.Equal(t, int32(0), mcpCalls.Load(), "frame reads and subsequent turns must stop after disconnect")
	})

	t.Run("scheduler eligibility filters unconfigured OAuth accounts before slot acquisition when global switch is off", func(t *testing.T) {
		gid := int64(720)
		accUnconfigured := *newOAuthVideoAccount(1, nil)
		accUnconfigured.Priority = 1
		accUnconfigured.GroupIDs = []int64{gid}

		accDisabled := *newOAuthVideoAccount(2, nil)
		accDisabled.Priority = 2
		accDisabled.GroupIDs = []int64{gid}
		accDisabled.Extra = map[string]any{"codex_video_read_bridge": false}

		accOptIn := *newOAuthVideoAccount(3, nil)
		accOptIn.Priority = 3
		accOptIn.GroupIDs = []int64{gid}
		accOptIn.Extra = map[string]any{"codex_video_read_bridge": true}

		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = false // global off
		svc := &OpenAIGatewayService{
			cfg:         cfg,
			accountRepo: &videoBridgeTestAccountRepo{accounts: []domain.Account{accUnconfigured, accDisabled, accOptIn}},
		}
		schedCtx := svc.withOpenAIVideoSchedulingChannelContext(context.Background(), &gid)

		require.Equal(t, "video_read_bridge_disabled", svc.OpenAIVideoCandidateVeto(schedCtx, &gid, &accUnconfigured, "gpt-5.4"))
		require.Equal(t, "video_read_bridge_disabled", svc.OpenAIVideoCandidateVeto(schedCtx, &gid, &accDisabled, "gpt-5.4"))
		require.Equal(t, "", svc.OpenAIVideoCandidateVeto(schedCtx, &gid, &accOptIn, "gpt-5.4"))

		sched := NewDefaultOpenAIAccountSchedulerState(svc, nil)
		req := domain.OpenAIAccountScheduleRequest{
			GroupID:            &gid,
			Platform:           domain.PlatformOpenAI,
			RequestedModel:     "gpt-5.4",
			RequiredCapability: domain.OpenAIEndpointCapabilityCodexVideoRead,
		}
		ok1, reason1 := sched.IsAccountRequestCompatibleReason(context.Background(), &accUnconfigured, req)
		require.False(t, ok1)
		require.Equal(t, "video_read_bridge_disabled", reason1)

		ok3, reason3 := sched.IsAccountRequestCompatibleReason(context.Background(), &accOptIn, req)
		require.True(t, ok3)
		require.Equal(t, "", reason3)
	})

	t.Run("preserves full earlier SSE frame usage details and partial SSE usage on stream failure", func(t *testing.T) {
		const stagedFileID = "file-00112233445566778899aaae"
		const remoteFileID = "file_remote_sse_usage_full"
		videoBytes := testVideoMP4Bytes()

		// Case A: usage with cache_write_tokens + TTL + reasoning_tokens arrives on an earlier SSE frame,
		// while response.completed carries no usage object.
		codexTurns := 0
		upstreamFull := &scriptedVideoUpstream{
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
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}, "Mcp-Session-Id": []string{"sess-u"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`))}, nil
					case "notifications/initialized":
						return &http.Response{StatusCode: http.StatusAccepted, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					default:
						raw, _ := json.Marshal(map[string]any{
							"jsonrpc": "2.0",
							"id":      1,
							"result":  map[string]any{"isError": false, "content": []map[string]any{{"type": "image", "mimeType": "image/png", "data": testVideoFrameBase64}}},
						})
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(raw))}, nil
					}
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					codexTurns++
					if codexTurns == 1 {
						sse := "event: response.in_progress\n" +
							`data: {"type":"response.in_progress","response":{"usage":{"input_tokens":300,"input_tokens_details":{"cached_tokens":50,"cache_write_tokens":120,"cache_write_tokens_details":{"ttl_30m_tokens":80,"ttl_12h_tokens":40}},"output_tokens":20,"output_tokens_details":{"reasoning_tokens":8},"total_tokens":320}}}` + "\n\n" +
							"event: response.completed\n" +
							`data: {"type":"response.completed","response":{"id":"resp_t1","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"fc_1","type":"function_call","call_id":"call_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}]}}` + "\n\n"
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
					}
					sse := "event: response.completed\n" +
						`data: {"type":"response.completed","response":{"id":"resp_t2","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"msg_2","type":"message","role":"assistant","content":[{"type":"output_text","text":"answer"}]}],"usage":{"input_tokens":100,"output_tokens":10,"total_tokens":110}}}` + "\n\n"
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
				}
				return nil, errors.New("unexpected request")
			},
		}

		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstreamFull}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		reqBody := testHostedVideoRequestJSON("gpt-5.4", stagedFileID)
		ctx := openaivideo.WithFile(context.Background(), stagedFileID, videoBytes)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody)).WithContext(ctx)

		res, err := svc.Forward(ctx, c, newOAuthVideoAccount(1, nil), reqBody)
		require.NoError(t, err)
		require.NotNil(t, res)
		require.Len(t, res.TurnUsages, 2)
		require.Equal(t, 120, res.TurnUsages[0].CacheCreationInputTokens)
		require.Equal(t, 80, res.TurnUsages[0].CacheCreation30mInputTokens)
		require.Equal(t, 40, res.TurnUsages[0].CacheCreation12hInputTokens)
		require.Equal(t, 50, res.TurnUsages[0].CacheReadInputTokens)
		require.Equal(t, int64(120), gjson.GetBytes(rec.Body.Bytes(), "usage.input_tokens_details.cache_write_tokens").Int())
		require.Equal(t, int64(80), gjson.GetBytes(rec.Body.Bytes(), "usage.input_tokens_details.cache_write_tokens_details.ttl_30m_tokens").Int())
		require.Equal(t, int64(8), gjson.GetBytes(rec.Body.Bytes(), "usage.output_tokens_details.reasoning_tokens").Int())

		// Case B: stream resets mid-turn after delivering SSE usage -> partial usage is retained for billing!
		upstreamReset := &scriptedVideoUpstream{
			handler: func(req *http.Request, _ []byte, _ int) (*http.Response, error) {
				switch {
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`))}, nil
				case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
					return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`))}, nil
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					pr, pw := io.Pipe()
					go func() {
						_, _ = pw.Write([]byte("event: response.in_progress\n" +
							`data: {"type":"response.in_progress","response":{"service_tier":"priority","usage":{"input_tokens":180,"output_tokens":22,"total_tokens":202}}}` + "\n\n"))
						_ = pw.CloseWithError(io.ErrUnexpectedEOF)
					}()
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: pr}, nil
				}
				return nil, errors.New("unexpected request")
			},
		}
		svcReset := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstreamReset}
		recReset := httptest.NewRecorder()
		cReset, _ := gin.CreateTestContext(recReset)
		reqBodyPrio := bytes.Replace(reqBody, []byte(`"model"`), []byte(`"service_tier": "priority", "model"`), 1)
		ctxReset := openaivideo.WithFile(context.Background(), stagedFileID, videoBytes)
		cReset.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBodyPrio)).WithContext(ctxReset)

		partialRes, errReset := svcReset.Forward(ctxReset, cReset, newOAuthVideoAccount(1, nil), reqBodyPrio)
		require.Error(t, errReset)
		require.NotNil(t, partialRes, "interrupted stream must retain already-received SSE usage")
		require.Equal(t, 180, partialRes.Usage.InputTokens)
		require.Equal(t, 22, partialRes.Usage.OutputTokens)
		require.Len(t, partialRes.TurnUsages, 1)
		require.Equal(t, "priority", *partialRes.TurnUsages[0].RequestedTier)
		require.Equal(t, "priority", *partialRes.TurnUsages[0].ServiceTier)
	})

	t.Run("single billable turn followed by usage-less failure prices at first turn tier", func(t *testing.T) {
		usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		userRepo := &openAIRecordUsageUserRepoStub{}
		subRepo := &openAIRecordUsageSubRepoStub{}
		svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
		svc.resolver = appbilling.NewModelPricingResolver(nil, videoTestBillingEngine(t, svc))

		gid := int64(740)
		chRepo := &videoBridgeTestChannelRepo{
			channels:  []domain.Channel{{ID: 1, Status: domain.StatusActive, GroupIDs: []int64{gid}}},
			platforms: map[int64]string{gid: domain.PlatformOpenAI},
		}
		svc.channelService = routing.NewChannelService(chRepo, nil, nil, nil)

		apiKey := &domain.APIKey{ID: 10, GroupID: &gid, Group: &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, RateMultiplier: 1.0}}
		user := &domain.User{ID: 20}
		account := &domain.Account{ID: 30, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}

		tierPriority := "priority"
		tierFlex := "flex"

		// Reference single-turn priority cost:
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result:  &domain.OpenAIForwardResult{RequestID: "r_ref_prio", Model: "gpt-5.4", BillingModel: "gpt-5.4", UpstreamModel: "gpt-5.4", ServiceTier: &tierPriority, Usage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500}},
			APIKey:  apiKey,
			User:    user,
			Account: account,
		}))
		prioCost := usageRepo.LastLog.TotalCost
		prioStats := *usageRepo.LastLog.AccountStatsCost

		// Turn 1 succeeded at priority, Turn 2 failed at flex with NO usage (so len(TurnUsages) == 1 while request-level tier says flex).
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &domain.OpenAIForwardResult{
				RequestID:     "r_one_turn_then_flex_fail",
				Model:         "gpt-5.4",
				BillingModel:  "gpt-5.4",
				UpstreamModel: "gpt-5.4",
				ServiceTier:   &tierFlex,

				Usage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500},
				TurnUsages: []domain.OpenAITurnUsage{
					{OpenAIUsage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500, ServiceTier: &tierPriority}},
				},
			},
			APIKey:  apiKey,
			User:    user,
			Account: account,
		}))
		require.InDelta(t, prioCost, usageRepo.LastLog.TotalCost, 1e-9, "sole billable turn must keep its own priority tier")
		require.NotNil(t, usageRepo.LastLog.AccountStatsCost)
		require.InDelta(t, prioStats, *usageRepo.LastLog.AccountStatsCost, 1e-9)
		require.NotNil(t, usageRepo.LastLog.ServiceTier)
		require.Equal(t, "priority", *usageRepo.LastLog.ServiceTier, "usageLog.ServiceTier must reflect the sole billable turn rather than a usage-less failed turn")

		// Free Fast path with sole billable priority turn followed by usage-less flex failure:
		// TotalCost stays priority while ActualCost is capped at standard (not flex).
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result:  &domain.OpenAIForwardResult{RequestID: "r_ref_std", Model: "gpt-5.4", BillingModel: "gpt-5.4", UpstreamModel: "gpt-5.4", Usage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500}},
			APIKey:  apiKey,
			User:    user,
			Account: account,
		}))
		stdActualCost := usageRepo.LastLog.ActualCost

		freeFastKey := &domain.APIKey{ID: 11, GroupID: &gid, Group: &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, RateMultiplier: 1.0, FreeOpenAIFast: true}}
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &domain.OpenAIForwardResult{
				RequestID:     "r_freefast_one_turn_then_flex_fail",
				Model:         "gpt-5.4",
				BillingModel:  "gpt-5.4",
				UpstreamModel: "gpt-5.4",
				ServiceTier:   &tierFlex,

				Usage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500},
				TurnUsages: []domain.OpenAITurnUsage{
					{OpenAIUsage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500, ServiceTier: &tierPriority}},
				},
			},
			APIKey:  freeFastKey,
			User:    user,
			Account: account,
		}))
		require.InDelta(t, prioCost, usageRepo.LastLog.TotalCost, 1e-9)
		require.InDelta(t, stdActualCost, usageRepo.LastLog.ActualCost, 1e-9)
	})
}
