package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestCodexVideoReadBridgePerTurnLongContextPricing(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	svc.resolver = appbilling.NewModelPricingResolver(nil, videoTestBillingEngine(t, svc))

	apiKey := &domain.APIKey{ID: 11, GroupID: new(int64(901)), Group: &domain.Group{ID: 901, Platform: domain.PlatformOpenAI, RateMultiplier: 1, LongContextPricingEnabled: true}}
	user := &domain.User{ID: 20}
	account := &domain.Account{
		ID:       30,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Extra:    map[string]any{"openai_long_context_billing_enabled": true},
	}

	// Single turn of 150k input tokens (below 272k GPT-5.4 long-context threshold).
	require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "resp_single_150k",
			Model:         "gpt-5.4",
			BillingModel:  "gpt-5.4",
			UpstreamModel: "gpt-5.4",
			Usage:         domain.OpenAIUsage{InputTokens: 150000, OutputTokens: 1000},
		},
		APIKey:  apiKey,
		User:    user,
		Account: account,
	}))
	single150kLog := usageRepo.LastLog
	require.NotNil(t, single150kLog)
	require.False(t, single150kLog.LongContextBillingApplied)

	// Single turn of 300k input tokens (crosses >272k long-context tier).
	require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "resp_single_300k",
			Model:         "gpt-5.4",
			BillingModel:  "gpt-5.4",
			UpstreamModel: "gpt-5.4",
			Usage:         domain.OpenAIUsage{InputTokens: 300000, OutputTokens: 2000},
		},
		APIKey:  apiKey,
		User:    user,
		Account: account,
	}))
	single300kLog := usageRepo.LastLog
	require.NotNil(t, single300kLog)
	require.True(t, single300kLog.LongContextBillingApplied)
	require.Greater(t, single300kLog.TotalCost, 2*single150kLog.TotalCost)

	// Two video_read turns of 150k input tokens each: aggregate tokens are 300k,
	// but neither turn exceeded the 272k threshold so cost must equal 2 * single150k.
	require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "resp_video_two_turns_150k",
			Model:         "gpt-5.4",
			BillingModel:  "gpt-5.4",
			UpstreamModel: "gpt-5.4",
			Usage:         domain.OpenAIUsage{InputTokens: 300000, OutputTokens: 2000},
			TurnUsages: []domain.OpenAITurnUsage{
				{OpenAIUsage: domain.OpenAIUsage{InputTokens: 150000, OutputTokens: 1000}},
				{OpenAIUsage: domain.OpenAIUsage{InputTokens: 150000, OutputTokens: 1000}},
			},
		},
		APIKey:  apiKey,
		User:    user,
		Account: account,
	}))
	multiTurnLog := usageRepo.LastLog
	require.NotNil(t, multiTurnLog)
	require.Equal(t, 300000, multiTurnLog.InputTokens)
	require.Equal(t, 2000, multiTurnLog.OutputTokens)
	require.False(t, multiTurnLog.LongContextBillingApplied)
	require.InDelta(t, 2*single150kLog.TotalCost, multiTurnLog.TotalCost, 1e-9)
}

func TestCodexVideoReadBridgeCyberPolicyAndFailedTurnUsageSettlement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const stagedFileID = "file-00112233445566778899eeff"
	videoBytes := testVideoMP4Bytes()
	reqBody := []byte(`{
		"model": "gpt-5.4",
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{"type": "message", "role": "user", "content": [
			{"type": "input_text", "text": "inspect"},
			{"type": "input_video_reference", "execution": "server", "file_id": "` + stagedFileID + `"}
		]}]
	}`)

	t.Run("http 400 cyber_policy on turn 2 marks cyber without account error and settles turn 1 tokens", func(t *testing.T) {
		const remoteFileID = "file_remote_cyber_http"
		var turn int
		upstream := &scriptedVideoUpstream{
			handler: func(req *http.Request, body []byte, _ int) (*http.Response, error) {
				switch {
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`))}, nil
				case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
					return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`))}, nil
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					turn++
					if turn == 1 {
						sse := "event: response.completed\n" +
							`data: {"type":"response.completed","response":{"id":"resp_cy_1","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"fc_1","type":"function_call","call_id":"call_vr_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}],"usage":{"input_tokens":110,"output_tokens":20,"total_tokens":130}}}` + "\n\n"
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}, nil
					}
					return &http.Response{
						StatusCode: http.StatusBadRequest,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"error":{"type":"invalid_request_error","code":"cyber_policy","message":"Blocked by cyber policy"}}`)),
					}, nil
				case req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp":
					if req.Method == http.MethodDelete {
						return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					}
					switch gjson.GetBytes(body, "method").String() {
					case "initialize":
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}, "Mcp-Session-Id": []string{"mcp-cy"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`))}, nil
					case "notifications/initialized":
						return &http.Response{StatusCode: http.StatusAccepted, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					case "tools/call":
						raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{"isError": false, "content": []map[string]any{{"type": "image", "mimeType": "image/png", "data": testVideoFrameBase64}}}})
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(raw))}, nil
					}
				}
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL.String())
				return nil, nil
			},
		}
		accountRepo := &videoBridgeTestAccountRepo{}
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, accountRepo: accountRepo}
		account := &domain.Account{ID: 95, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "tok", "chatgpt_account_id": "acct_95"}}

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody))
		c.Request = req.WithContext(openaivideo.WithFile(req.Context(), stagedFileID, videoBytes))

		res, err := svc.Forward(c.Request.Context(), c, account, reqBody)
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Equal(t, "cyber_policy", gjson.GetBytes(rec.Body.Bytes(), "error.code").String())
		require.Equal(t, 0, accountRepo.setErrorCalls)
		mark := GetOpsCyberPolicy(c)
		require.NotNil(t, mark)
		require.Equal(t, http.StatusBadRequest, mark.UpstreamStatus)
		require.Equal(t, 110, mark.UpstreamInTok)
		require.NotNil(t, res)
		require.Equal(t, 110, res.Usage.InputTokens)
	})

	t.Run("sse response.failed settles failed turn usage and marks cyber_policy when applicable", func(t *testing.T) {
		for _, isCyber := range []bool{true, false} {
			code := "server_error"
			wantStatus := http.StatusBadGateway
			if isCyber {
				code = "cyber_policy"
				wantStatus = http.StatusBadRequest
			}
			const remoteFileID = "file_remote_sse_failed"
			upstream := &scriptedVideoUpstream{
				handler: func(req *http.Request, _ []byte, _ int) (*http.Response, error) {
					switch {
					case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`))}, nil
					case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
						return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
					case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`))}, nil
					case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
						sse := "event: response.failed\n" +
							`data: {"type":"response.failed","response":{"id":"resp_fail_1","status":"failed","error":{"code":"` + code + `","message":"terminal failure"},"usage":{"input_tokens":95,"output_tokens":12,"total_tokens":107}}}` + "\n\n"
						return &http.Response{
							StatusCode: http.StatusOK,
							Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "X-Request-Id": []string{"req-sse-fail"}},
							Body:       io.NopCloser(strings.NewReader(sse)),
						}, nil
					}
					t.Fatalf("unexpected request: %s %s", req.Method, req.URL.String())
					return nil, nil
				},
			}
			cfg := &config.Config{}
			cfg.Gateway.CodexVideoReadBridgeEnabled = true
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
			account := &domain.Account{ID: 96, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "tok", "chatgpt_account_id": "acct_96"}}

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody))
			c.Request = req.WithContext(openaivideo.WithFile(req.Context(), stagedFileID, videoBytes))

			res, err := svc.Forward(c.Request.Context(), c, account, reqBody)
			require.Error(t, err)
			require.Equal(t, wantStatus, rec.Code)
			require.NotNil(t, res, "failed SSE turn carrying response.usage must be settled")
			require.Equal(t, 95, res.Usage.InputTokens)
			require.Equal(t, 12, res.Usage.OutputTokens)
			if isCyber {
				mark := GetOpsCyberPolicy(c)
				require.NotNil(t, mark)
				require.Equal(t, 95, mark.UpstreamInTok)
				require.Equal(t, 12, mark.UpstreamOutTok)
				require.Equal(t, "cyber_policy", gjson.GetBytes(rec.Body.Bytes(), "error.code").String())
			} else {
				require.Nil(t, GetOpsCyberPolicy(c))
			}
		}
	})
}

func TestCodexVideoReadBridgeRound2Regressions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("opt-in lookup caches default-off database result per group", func(t *testing.T) {
		gid := int64(610)
		apiKey := &domain.APIKey{ID: 1, GroupID: &gid, Group: &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, Status: domain.StatusActive}}
		repo := &videoBridgeTestAccountRepo{
			accounts: []domain.Account{{
				ID:          1,
				Platform:    domain.PlatformOpenAI,
				Type:        domain.AccountTypeOAuth,
				Status:      domain.StatusActive,
				Schedulable: true,
				GroupIDs:    []int64{gid},
				Credentials: map[string]any{"access_token": "tok", "chatgpt_account_id": "acct_1"},
			}},
		}
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = false
		svc := &OpenAIGatewayService{cfg: cfg, accountRepo: repo}

		for range 5 {
			require.False(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(context.Background(), apiKey))
		}
		require.Equal(t, 1, repo.listCandidatesCalls, "default-off repeated checks must hit per-group opt-in cache")

		repo.accounts[0].Extra = map[string]any{"codex_video_read_bridge": true}
		svc.InvalidateVideoOptInCache()
		require.True(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(context.Background(), apiKey))
		require.Equal(t, 2, repo.listCandidatesCalls)
	})

	t.Run("composite pool channel mapping resolves Spark before candidate filtering", func(t *testing.T) {
		gid := int64(620)
		chRepo := &videoBridgeTestChannelRepo{
			channels: []domain.Channel{{
				ID:       1,
				Name:     "pool-ch",
				Status:   domain.StatusActive,
				GroupIDs: []int64{gid},
				ModelMapping: map[string]map[string]string{
					domain.PlatformOpenAI: {
						"pool-public-video": "gpt-5.3-codex-spark",
						"gpt-5.4":           "gpt-5.3-codex-spark",
					},
				},
			}},
			platforms: map[int64]string{gid: domain.PlatformComposite},
		}
		chSvc := routing.NewChannelService(chRepo, nil, nil, nil)
		accSparkViaChannelAlias := domain.Account{
			ID:          21,
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeOAuth,
			Status:      domain.StatusActive,
			Schedulable: true,
			GroupIDs:    []int64{gid},
			Credentials: map[string]any{
				"access_token":       "tok",
				"chatgpt_account_id": "acct_21",
				"model_mapping":      map[string]any{"pool-public-video": "gpt-5.4"},
			},
		}
		accSparkViaChannelNative := domain.Account{
			ID:          22,
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeOAuth,
			Status:      domain.StatusActive,
			Schedulable: true,
			GroupIDs:    []int64{gid},
			Credentials: map[string]any{
				"access_token":       "tok2",
				"chatgpt_account_id": "acct_22",
			},
		}
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		svc := &OpenAIGatewayService{
			cfg:            cfg,
			channelService: chSvc,
			accountRepo:    &videoBridgeTestAccountRepo{accounts: []domain.Account{accSparkViaChannelAlias, accSparkViaChannelNative}},
		}

		poolCtx := routing.WithCompositeCandidatePlatforms(context.Background(), []string{domain.PlatformOpenAI, domain.PlatformAnthropic})
		poolCtx = svc.withOpenAIVideoSchedulingChannelContext(poolCtx, &gid)

		require.True(t, isOpenAIVideoReadModelUnsupportedForAccount(poolCtx, nil, nil, &accSparkViaChannelAlias, "pool-public-video"))
		reason := svc.OpenAIVideoCandidateVeto(poolCtx, &gid, &accSparkViaChannelAlias, "pool-public-video")
		require.Equal(t, "video_read_spark_unsupported", reason)

		require.True(t, isOpenAIVideoReadModelUnsupportedForAccount(poolCtx, nil, nil, &accSparkViaChannelNative, "gpt-5.4"))
		nativeReason := svc.OpenAIVideoCandidateVeto(poolCtx, &gid, &accSparkViaChannelNative, "gpt-5.4")
		require.Equal(t, "video_read_spark_unsupported", nativeReason)

		apiKey := &domain.APIKey{ID: 2, GroupID: &gid, Group: &domain.Group{ID: gid, Platform: domain.PlatformComposite}}
		sparkModel, unsupported := svc.OpenAIVideoReadSparkModelUnsupported(poolCtx, apiKey, "pool-public-video")
		require.True(t, unsupported)
		require.Equal(t, "gpt-5.3-codex-spark", sparkModel)

		nativeSparkModel, nativeUnsupported := svc.OpenAIVideoReadSparkModelUnsupported(poolCtx, apiKey, "gpt-5.4")
		require.True(t, nativeUnsupported)
		require.Equal(t, "gpt-5.3-codex-spark", nativeSparkModel)
	})

	t.Run("stalled Codex SSE stream enforces stream_data_interval_timeout", func(t *testing.T) {
		const stagedFileID = "file-00112233445566778899aaaa"
		const remoteFileID = "file_remote_stalled_sse"
		videoBytes := testVideoMP4Bytes()

		upstream := &scriptedVideoUpstream{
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
						_, _ = pw.Write([]byte("event: response.created\ndata: {\"type\":\"response.created\"}\n\n"))
						<-req.Context().Done()
						_ = pw.CloseWithError(req.Context().Err())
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
		cfg.Gateway.StreamDataIntervalTimeout = 1
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
		account := &domain.Account{ID: 98, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "tok", "chatgpt_account_id": "acct_98"}}

		reqBody := []byte(`{
			"model": "gpt-5.4",
			"tools": [{"type": "video_read", "execution": "server"}],
			"input": [{"type": "message", "role": "user", "content": [
				{"type": "input_text", "text": "inspect"},
				{"type": "input_video_reference", "execution": "server", "file_id": "` + stagedFileID + `"}
			]}]
		}`)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody))
		c.Request = req.WithContext(openaivideo.WithFile(req.Context(), stagedFileID, videoBytes))

		start := time.Now()
		_, err := svc.Forward(c.Request.Context(), c, account, reqBody)
		require.Error(t, err)
		require.Equal(t, http.StatusBadGateway, rec.Code)
		require.Less(t, time.Since(start), 3*time.Second)
	})

	t.Run("per-turn service_tier resolution prices priority turn 1 and flex turn 2 individually", func(t *testing.T) {
		usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		userRepo := &openAIRecordUsageUserRepoStub{}
		subRepo := &openAIRecordUsageSubRepoStub{}
		svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
		svc.resolver = appbilling.NewModelPricingResolver(nil, videoTestBillingEngine(t, svc))

		gid := int64(630)
		chRepo := &videoBridgeTestChannelRepo{
			channels:  []domain.Channel{{ID: 1, Status: domain.StatusActive, GroupIDs: []int64{gid}}},
			platforms: map[int64]string{gid: domain.PlatformOpenAI},
		}
		svc.channelService = routing.NewChannelService(chRepo, nil, nil, nil)

		apiKey := &domain.APIKey{ID: 10, GroupID: &gid, Group: &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, RateMultiplier: 1.0}}
		user := &domain.User{ID: 20}
		// domain.APIKey credential trusts upstream observed tier downgrades (priority -> flex).
		account := &domain.Account{ID: 30, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}

		tierPriority := "priority"
		tierFlex := "flex"

		// Reference single-turn priority cost:
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result:  &domain.OpenAIForwardResult{RequestID: "r_prio", Model: "gpt-5.4", BillingModel: "gpt-5.4", UpstreamModel: "gpt-5.4", ServiceTier: &tierPriority, Usage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500}},
			APIKey:  apiKey,
			User:    user,
			Account: account,
		}))
		prioCost := usageRepo.LastLog.TotalCost
		require.NotNil(t, usageRepo.LastLog.AccountStatsCost)
		prioStats := *usageRepo.LastLog.AccountStatsCost

		// Reference single-turn flex cost:
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result:  &domain.OpenAIForwardResult{RequestID: "r_flex", Model: "gpt-5.4", BillingModel: "gpt-5.4", UpstreamModel: "gpt-5.4", ServiceTier: &tierFlex, Usage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500}},
			APIKey:  apiKey,
			User:    user,
			Account: account,
		}))
		flexCost := usageRepo.LastLog.TotalCost
		require.NotNil(t, usageRepo.LastLog.AccountStatsCost)
		flexStats := *usageRepo.LastLog.AccountStatsCost
		require.Greater(t, prioCost, flexCost)

		// Mixed 2-turn request: Turn 1 served at priority, Turn 2 downgraded to flex.
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &domain.OpenAIForwardResult{
				RequestID:     "r_mixed_tiers",
				Model:         "gpt-5.4",
				BillingModel:  "gpt-5.4",
				UpstreamModel: "gpt-5.4",
				ServiceTier:   &tierPriority,

				Usage: domain.OpenAIUsage{InputTokens: 2000, OutputTokens: 1000},
				TurnUsages: []domain.OpenAITurnUsage{
					{OpenAIUsage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500, ServiceTier: &tierPriority}},
					{OpenAIUsage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500, ServiceTier: &tierFlex}},
				},
			},
			APIKey:  apiKey,
			User:    user,
			Account: account,
		}))
		mixedLog := usageRepo.LastLog
		require.InDelta(t, prioCost+flexCost, mixedLog.TotalCost, 1e-9)
		require.NotNil(t, mixedLog.AccountStatsCost)
		require.InDelta(t, prioStats+flexStats, *mixedLog.AccountStatsCost, 1e-9)

		// Reference single-turn standard cost:
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result:  &domain.OpenAIForwardResult{RequestID: "r_std", Model: "gpt-5.4", BillingModel: "gpt-5.4", UpstreamModel: "gpt-5.4", Usage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500}},
			APIKey:  apiKey,
			User:    user,
			Account: account,
		}))
		stdCost := usageRepo.LastLog.TotalCost
		require.Less(t, stdCost, prioCost)

		// Turn 1 priority + Turn 2 standard (empty Requested/Observed with HasTurnServiceTier=true)
		// must NOT inherit result.ServiceTier ("priority") on Turn 2.
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &domain.OpenAIForwardResult{
				RequestID:     "r_prio_then_std",
				Model:         "gpt-5.4",
				BillingModel:  "gpt-5.4",
				UpstreamModel: "gpt-5.4",
				ServiceTier:   &tierPriority,
				Usage:         domain.OpenAIUsage{InputTokens: 2000, OutputTokens: 1000},
				TurnUsages: []domain.OpenAITurnUsage{
					{OpenAIUsage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500, ServiceTier: &tierPriority}},
					{OpenAIUsage: domain.OpenAIUsage{InputTokens: 1000, OutputTokens: 500}},
				},
			},
			APIKey:  apiKey,
			User:    user,
			Account: account,
		}))
		require.InDelta(t, prioCost+stdCost, usageRepo.LastLog.TotalCost, 1e-9)
	})
}

func testHostedVideoRequestJSON(model, fileID string) []byte {
	return []byte(`{
		"model": "` + model + `",
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{"type": "message", "role": "user", "content": [
			{"type": "input_text", "text": "inspect"},
			{"type": "input_video_reference", "execution": "server", "file_id": "` + fileID + `"}
		]}]
	}`)
}

func newOAuthVideoAccount(id int64, extra map[string]any) *domain.Account {
	return &domain.Account{
		ID:          id,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Extra:       extra,
		Credentials: map[string]any{
			"access_token":       "tok",
			"chatgpt_account_id": "acct_video",
		},
	}
}

func videoTestBillingEngine(t *testing.T, svc *OpenAIGatewayService) *appbilling.BillingService {
	t.Helper()
	engine, ok := svc.billingService.(*appbilling.BillingService)
	require.True(t, ok)
	return engine
}
