package gateway

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const testVideoFrameBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"

func testVideoMP4Bytes() []byte {
	box := func(typ string, parts ...[]byte) []byte {
		joined := bytes.Join(parts, nil)
		out := make([]byte, 8, 8+len(joined))
		out = append(out, joined...)
		binary.BigEndian.PutUint32(out[:4], uint32(len(out)))
		copy(out[4:8], typ)
		return out
	}
	ftyp := box("ftyp", []byte("isom\x00\x00\x02\x00isommp42"))
	hdlr := box("hdlr", make([]byte, 8), []byte("vide"), make([]byte, 13))
	moov := box("moov", box("trak", box("mdia", hdlr)))
	mdat := box("mdat", bytes.Repeat([]byte{0x5A}, 256))
	return bytes.Join([][]byte{ftyp, moov, mdat}, nil)
}

type videoBridgeTestChannelRepo struct {
	ports.ChannelRepository
	channels  []domain.Channel
	platforms map[int64]string
	listErr   error
}

func (r *videoBridgeTestChannelRepo) ListAll(context.Context) ([]domain.Channel, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	return r.channels, nil
}

func (r *videoBridgeTestChannelRepo) GetGroupPlatforms(context.Context, []int64) (map[int64]string, error) {
	return r.platforms, nil
}

type videoBridgeTestAccountRepo struct {
	ports.AccountRepository
	accounts            []domain.Account
	setErrorCalls       int
	listCandidatesCalls int
}

func (r *videoBridgeTestAccountRepo) ListSchedulableByGroupIDAndPlatform(_ context.Context, groupID int64, platform string) ([]domain.Account, error) {
	var out []domain.Account
	for _, acc := range r.accounts {
		if acc.Platform != platform || !acc.IsSchedulable() {
			continue
		}
		for _, gid := range acc.GroupIDs {
			if gid == groupID {
				out = append(out, acc)
				break
			}
		}
	}
	return out, nil
}

func (r *videoBridgeTestAccountRepo) ListSchedulableUngroupedByPlatform(_ context.Context, platform string) ([]domain.Account, error) {
	var out []domain.Account
	for _, acc := range r.accounts {
		if acc.Platform == platform && acc.IsSchedulable() && len(acc.GroupIDs) == 0 {
			out = append(out, acc)
		}
	}
	return out, nil
}

func (r *videoBridgeTestAccountRepo) ListModelAvailabilityCandidates(_ context.Context, groupID *int64, platforms []string, includeGrouped bool) ([]domain.Account, error) {
	r.listCandidatesCalls++
	var out []domain.Account
	for _, acc := range r.accounts {
		if acc.Status != domain.StatusActive || !acc.Schedulable {
			continue
		}
		if len(platforms) > 0 {
			matched := false
			for _, p := range platforms {
				if acc.Platform == p {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if groupID == nil {
			if !includeGrouped && len(acc.GroupIDs) > 0 {
				continue
			}
			out = append(out, acc)
			continue
		}
		for _, gid := range acc.GroupIDs {
			if gid == *groupID {
				out = append(out, acc)
				break
			}
		}
	}
	return out, nil
}

func (r *videoBridgeTestAccountRepo) SetError(context.Context, int64, string) error {
	r.setErrorCalls++
	return nil
}

type capturedVideoUpstreamReq struct {
	method            string
	url               string
	host              string
	headers           http.Header
	body              []byte
	redirectsDisabled bool
	accountID         int64
}

type scriptedVideoUpstream struct {
	mu      sync.Mutex
	reqs    []capturedVideoUpstreamReq
	handler func(req *http.Request, body []byte, seq int) (*http.Response, error)
}

func (u *scriptedVideoUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		var err error
		body, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
	}
	if req.Header.Get("Content-Encoding") == "zstd" {
		decoder, e := zstd.NewReader(nil)
		if e != nil {
			return nil, e
		}
		defer decoder.Close()
		body, e = decoder.DecodeAll(body, nil)
		if e != nil {
			return nil, e
		}
	}
	u.mu.Lock()
	seq := len(u.reqs)
	u.reqs = append(u.reqs, capturedVideoUpstreamReq{
		method:            req.Method,
		url:               req.URL.String(),
		host:              req.Host,
		headers:           req.Header.Clone(),
		body:              body,
		redirectsDisabled: accounttransport.HTTPUpstreamRedirectsDisabled(req.Context()),
		accountID:         accountID,
	})
	fn := u.handler
	u.mu.Unlock()
	return fn(req, body, seq)
}

func (u *scriptedVideoUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxyURL, accountID, accountConcurrency)
}

func (u *scriptedVideoUpstream) snapshot() []capturedVideoUpstreamReq {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]capturedVideoUpstreamReq, len(u.reqs))
	copy(out, u.reqs)
	return out
}

func TestSupportsOpenAIEndpointCapabilityCodexVideoRead(t *testing.T) {
	validBase := func() *domain.Account {
		return &domain.Account{
			ID:       1,
			Platform: domain.PlatformOpenAI,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token":       "oauth-access-token",
				"chatgpt_account_id": "acct_123",
			},
		}
	}

	tests := []struct {
		name   string
		mutate func(*domain.Account) *domain.Account
		want   bool
	}{
		{
			name:   "direct openai oauth with chatgpt_account_id is supported",
			mutate: func(a *domain.Account) *domain.Account { return a },
			want:   true,
		},
		{
			name:   "nil account is unsupported",
			mutate: func(*domain.Account) *domain.Account { return nil },
			want:   false,
		},
		{
			name: "non-openai platform is unsupported",
			mutate: func(a *domain.Account) *domain.Account {
				a.Platform = domain.PlatformAnthropic
				return a
			},
			want: false,
		},
		{
			name: "apikey without opt-in is unsupported",
			mutate: func(a *domain.Account) *domain.Account {
				a.Type = domain.AccountTypeAPIKey
				return a
			},
			want: false,
		},
		{
			name: "setup_token account is unsupported",
			mutate: func(a *domain.Account) *domain.Account {
				a.Type = domain.AccountTypeSetupToken
				return a
			},
			want: false,
		},
		{
			name: "missing chatgpt_account_id is unsupported",
			mutate: func(a *domain.Account) *domain.Account {
				delete(a.Credentials, "chatgpt_account_id")
				return a
			},
			want: false,
		},
		{
			name: "openai pat credential is unsupported",
			mutate: func(a *domain.Account) *domain.Account {
				a.Credentials["auth_mode"] = domain.OpenAIAuthModePersonalAccessToken
				return a
			},
			want: false,
		},
		{
			name: "agent identity account is unsupported",
			mutate: func(a *domain.Account) *domain.Account {
				a.Credentials["auth_mode"] = domain.OpenAIAuthModeAgentIdentity
				return a
			},
			want: false,
		},
		{
			name: "passthrough account is unsupported",
			mutate: func(a *domain.Account) *domain.Account {
				a.Extra = map[string]any{"openai_passthrough": true}
				return a
			},
			want: false,
		},
		{
			name: "shadow account is unsupported",
			mutate: func(a *domain.Account) *domain.Account {
				parentID := int64(99)
				a.ParentAccountID = &parentID
				return a
			},
			want: false,
		},
		{
			name: "account extra override false disables capability",
			mutate: func(a *domain.Account) *domain.Account {
				a.Extra = map[string]any{"codex_video_read_bridge": false}
				return a
			},
			want: false,
		},
		{
			name: "nested openai override false disables capability",
			mutate: func(a *domain.Account) *domain.Account {
				a.Extra = map[string]any{
					"openai": map[string]any{"codex_video_read_bridge_enabled": false},
				}
				return a
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			acc := tt.mutate(validBase())
			require.Equal(t, tt.want, acc.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityCodexVideoRead))
		})
	}
}

func TestCodexVideoReadBridgeFeatureGatePrecedence(t *testing.T) {
	ctx := context.Background()
	groupID := int64(501)
	openAIKey := &domain.APIKey{
		ID:      11,
		GroupID: &groupID,
		Group:   &domain.Group{ID: groupID, Platform: domain.PlatformOpenAI},
	}
	anthropicKey := &domain.APIKey{
		ID:      12,
		GroupID: &groupID,
		Group:   &domain.Group{ID: groupID, Platform: domain.PlatformAnthropic},
	}

	makeService := func(global bool, channelOverride *bool, accounts []domain.Account) *OpenAIGatewayService {
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = global

		var channelSvc GatewayChannelReader
		if channelOverride != nil {
			channelSvc = routing.NewChannelService(&videoBridgeTestChannelRepo{
				channels: []domain.Channel{{
					ID:       1,
					Status:   domain.StatusActive,
					GroupIDs: []int64{groupID},
					FeaturesConfig: map[string]any{
						"codex_video_read_bridge": *channelOverride,
					},
				}},
				platforms: map[int64]string{groupID: domain.PlatformOpenAI},
			}, nil, nil, nil)
		}
		return &OpenAIGatewayService{
			cfg:            cfg,
			channelService: channelSvc,
			accountRepo:    &videoBridgeTestAccountRepo{accounts: accounts},
		}
	}

	boolPtr := func(v bool) *bool { return &v }
	oauthAccount := func(override *bool) *domain.Account {
		acc := &domain.Account{
			ID:          101,
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeOAuth,
			Status:      domain.StatusActive,
			Schedulable: true,
			GroupIDs:    []int64{groupID},
			Credentials: map[string]any{
				"access_token":       "tok",
				"chatgpt_account_id": "acct_1",
			},
		}
		if override != nil {
			acc.Extra = map[string]any{"codex_video_read_bridge": *override}
		}
		return acc
	}

	t.Run("default global false", func(t *testing.T) {
		svc := makeService(false, nil, nil)
		require.False(t, svc.IsCodexVideoReadBridgeEnabled(ctx, oauthAccount(nil), openAIKey))
		require.False(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, openAIKey))
	})

	t.Run("global true", func(t *testing.T) {
		svc := makeService(true, nil, nil)
		require.True(t, svc.IsCodexVideoReadBridgeEnabled(ctx, oauthAccount(nil), openAIKey))
		require.True(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, openAIKey))
		require.False(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, anthropicKey))
	})

	t.Run("channel override beats global", func(t *testing.T) {
		svcEnable := makeService(false, boolPtr(true), nil)
		require.True(t, svcEnable.IsCodexVideoReadBridgeEnabled(ctx, oauthAccount(nil), openAIKey))
		require.True(t, svcEnable.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, openAIKey))

		svcDisable := makeService(true, boolPtr(false), nil)
		require.False(t, svcDisable.IsCodexVideoReadBridgeEnabled(ctx, oauthAccount(nil), openAIKey))
		require.False(t, svcDisable.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, openAIKey))
	})

	t.Run("account override beats channel and global", func(t *testing.T) {
		optInAcc := *oauthAccount(boolPtr(true))
		svc := makeService(false, boolPtr(false), []domain.Account{optInAcc})
		require.True(t, svc.IsCodexVideoReadBridgeEnabled(ctx, &optInAcc, openAIKey))
		require.True(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, openAIKey))

		optOutAcc := *oauthAccount(boolPtr(false))
		svcGlobalOn := makeService(true, boolPtr(true), []domain.Account{optOutAcc})
		require.False(t, svcGlobalOn.IsCodexVideoReadBridgeEnabled(ctx, &optOutAcc, openAIKey))
	})

	t.Run("apikey account opt-in enables staging without global policy", func(t *testing.T) {
		apiKeyAcc := domain.Account{
			ID:          202,
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeAPIKey,
			Status:      domain.StatusActive,
			Schedulable: true,
			GroupIDs:    []int64{groupID},
			Credentials: map[string]any{"api_key": "sk-test"},
			Extra:       map[string]any{"codex_video_read_bridge": true, "openai_responses_supported": true},
		}
		svc := makeService(false, boolPtr(false), []domain.Account{apiKeyAcc})
		require.True(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, openAIKey))
		require.False(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, anthropicKey))
		require.True(t, svc.IsCodexVideoReadBridgeEnabled(ctx, &apiKeyAcc, openAIKey))
		require.Empty(t, svc.OpenAIVideoCandidateVeto(ctx, &groupID, &apiKeyAcc, "gpt-5.4"))
		svc.cfg.Gateway.CodexVideoReadStagingDisabled = true
		require.False(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, openAIKey))
		require.False(t, svc.IsCodexVideoReadBridgeEnabled(ctx, &apiKeyAcc, openAIKey))
		apiKeyAcc.Extra = map[string]any{"codex_video_read_bridge": true, "openai_responses_supported": false}
		require.False(t, makeService(false, nil, []domain.Account{apiKeyAcc}).IsCodexVideoReadBridgeEnabledForAPIKey(ctx, openAIKey))
		apiKeyAcc.Extra = nil
		svc = makeService(true, boolPtr(true), []domain.Account{apiKeyAcc})
		require.False(t, svc.IsCodexVideoReadBridgeEnabled(ctx, &apiKeyAcc, openAIKey))
		require.Equal(t, "video_read_bridge_disabled", svc.OpenAIVideoCandidateVeto(ctx, &groupID, &apiKeyAcc, "gpt-5.4"))
	})
}

func TestForwardOpenAICodexVideoReadFullLoop(t *testing.T) {
	gin.SetMode(gin.TestMode)

	videoBytes := testVideoMP4Bytes()
	const stagedFileID = "file-aabbccddeeff001122334455"
	const remoteFileID = "file_remote_codex_01"
	var codexTurn int

	upstream := &scriptedVideoUpstream{}
	upstream.handler = func(req *http.Request, body []byte, _ int) (*http.Response, error) {
		switch {
		case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(
					`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`,
				)),
			}, nil

		case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
			return &http.Response{
				StatusCode: http.StatusCreated,
				Header:     http.Header{},
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil

		case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`)),
			}, nil

		case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
			codexTurn++
			if codexTurn == 1 {
				sse := "event: response.completed\n" +
					`data: {"type":"response.completed","response":{"id":"resp_turn_1","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"rs_1","type":"reasoning","encrypted_content":"enc_turn_1","summary":[{"type":"summary_text","text":"inspecting clip"}]},{"id":"fc_1","type":"function_call","call_id":"call_vr_1","name":"video_read","arguments":"{\"start\":0,\"end\":2,\"fps\":1}"}],"usage":{"input_tokens":110,"output_tokens":30,"total_tokens":140}}}` + "\n\n"
				return &http.Response{
					StatusCode: http.StatusOK,
					Header: http.Header{
						"Content-Type": []string{"text/event-stream; charset=utf-8"},
						"X-Request-Id": []string{"req-turn-1"},
					},
					Body: io.NopCloser(strings.NewReader(sse)),
				}, nil
			}
			sse := "event: response.completed\n" +
				`data: {"type":"response.completed","response":{"id":"resp_turn_2","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"rs_2","type":"reasoning","summary":[{"type":"summary_text","text":"analyzing extracted frames"}]},{"id":"msg_1","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"Two frames verified."}]}],"usage":{"input_tokens":240,"output_tokens":45,"total_tokens":285}}}` + "\n\n"
			return &http.Response{
				StatusCode: http.StatusOK,
				Header: http.Header{
					"Content-Type": []string{"text/event-stream; charset=utf-8"},
					"X-Request-Id": []string{"req-turn-2"},
				},
				Body: io.NopCloser(strings.NewReader(sse)),
			}, nil

		case req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp":
			if req.Method == http.MethodDelete {
				return &http.Response{
					StatusCode: http.StatusNoContent,
					Header:     http.Header{},
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}
			method := gjson.GetBytes(body, "method").String()
			switch method {
			case "initialize":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header: http.Header{
						"Content-Type":   []string{"application/json"},
						"Mcp-Session-Id": []string{"mcp-sess-42"},
					},
					Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`)),
				}, nil
			case "notifications/initialized":
				return &http.Response{
					StatusCode: http.StatusAccepted,
					Header:     http.Header{},
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			case "tools/call":
				mcpResp := map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"result": map[string]any{
						"isError": false,
						"content": []map[string]any{
							{"type": "text", "text": "Frame at 0.00s:"},
							{"type": "image", "mimeType": "image/png", "data": testVideoFrameBase64},
							{"type": "text", "text": "Frame at 1.00s:"},
							{"type": "image", "mimeType": "image/png", "data": testVideoFrameBase64},
						},
					},
				}
				raw, _ := json.Marshal(mcpResp)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(raw)),
				}, nil
			}
		}
		t.Fatalf("unexpected upstream call: %s %s", req.Method, req.URL.String())
		return nil, nil
	}

	cfg := &config.Config{}
	cfg.Gateway.CodexVideoReadBridgeEnabled = true
	svc := &OpenAIGatewayService{
		cfg:          cfg,
		httpUpstream: upstream,
	}
	account := &domain.Account{
		ID:          77,
		Name:        "codex-oauth",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 2,
		Credentials: map[string]any{
			"access_token":       "oauth-secret-token",
			"chatgpt_account_id": "acct_codex_77",
			"model_mapping": map[string]any{
				"custom-video-pro": "gpt-5.4-high",
			},
		},
	}

	reqBody := []byte(`{
		"model": "custom-video-pro",
		"instructions": "Describe the frames accurately.",
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{
			"type": "message",
			"role": "user",
			"content": [
				{"type": "input_text", "text": "Inspect this clip."},
				{"type": "input_video_reference", "execution": "server", "file_id": "` + stagedFileID + `"}
			]
		}]
	}`)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(openaivideo.WithFile(req.Context(), stagedFileID, videoBytes))
	c.Request = req

	result, err := svc.Forward(req.Context(), c, account, reqBody)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	// Validate captured upstream requests and security invariants.
	reqs := upstream.snapshot()
	require.Len(t, reqs, 9)
	for i, captured := range reqs {
		require.True(t, captured.redirectsDisabled, "request %d (%s %s) must disable redirects", i, captured.method, captured.url)
		require.Equal(t, account.ID, captured.accountID)
	}

	// Request 0: POST /backend-api/files
	require.Equal(t, "https://chatgpt.com/backend-api/files", reqs[0].url)
	require.Equal(t, "Bearer oauth-secret-token", reqs[0].headers.Get("Authorization"))
	require.Equal(t, "acct_codex_77", reqs[0].headers.Get("ChatGPT-Account-ID"))
	require.Equal(t, int64(len(videoBytes)), gjson.GetBytes(reqs[0].body, "file_size").Int())

	// Request 1: PUT signed blob URL must strip all ChatGPT credentials.
	require.Equal(t, http.MethodPut, reqs[1].method)
	require.Empty(t, reqs[1].headers.Get("Authorization"))
	require.Empty(t, reqs[1].headers.Get("ChatGPT-Account-ID"))
	require.Equal(t, "BlockBlob", reqs[1].headers.Get("x-ms-blob-type"))
	require.Equal(t, videoBytes, reqs[1].body)

	// Request 3: Turn 1 Codex OAuth inference request.
	require.Equal(t, appsettings.ChatgptCodexURL, reqs[3].url)
	require.Equal(t, "chatgpt.com", reqs[3].host)
	require.Equal(t, "gpt-5.4", gjson.GetBytes(reqs[3].body, "model").String())
	require.False(t, gjson.GetBytes(reqs[3].body, "store").Bool())
	require.True(t, gjson.GetBytes(reqs[3].body, "stream").Bool())
	require.Equal(t, "function", gjson.GetBytes(reqs[3].body, "tools.0.type").String())
	require.Equal(t, "video_read", gjson.GetBytes(reqs[3].body, "tools.0.name").String())
	require.NotNil(t, result.ReasoningEffort)
	require.Equal(t, "high", *result.ReasoningEffort)

	// Request 7: MCP DELETE session cleanup.
	require.Equal(t, http.MethodDelete, reqs[7].method)
	require.Equal(t, "mcp-sess-42", reqs[7].headers.Get("Mcp-Session-Id"))

	// Request 8: Turn 2 Codex OAuth inference request includes encrypted reasoning and function_call_output frames.
	require.Equal(t, appsettings.ChatgptCodexURL, reqs[8].url)
	require.Contains(t, string(reqs[8].body), "enc_turn_1")
	require.Contains(t, string(reqs[8].body), "data:image/png;base64,"+testVideoFrameBase64)

	// Final client payload checks.
	respBytes := rec.Body.Bytes()
	require.Equal(t, "custom-video-pro", gjson.GetBytes(respBytes, "model").String())
	require.Equal(t, "video_read", gjson.GetBytes(respBytes, "tools.0.type").String())
	require.Equal(t, "video_read_call", gjson.GetBytes(respBytes, "output.0.type").String())
	require.Equal(t, "completed", gjson.GetBytes(respBytes, "output.0.status").String())
	require.Equal(t, "reasoning", gjson.GetBytes(respBytes, "output.1.type").String())
	require.Equal(t, "message", gjson.GetBytes(respBytes, "output.2.type").String())
	require.Equal(t, "Two frames verified.", gjson.GetBytes(respBytes, "output.2.content.0.text").String())
	require.Equal(t, int64(350), gjson.GetBytes(respBytes, "usage.input_tokens").Int())
	require.Equal(t, int64(75), gjson.GetBytes(respBytes, "usage.output_tokens").Int())
	require.Equal(t, int64(425), gjson.GetBytes(respBytes, "usage.total_tokens").Int())

	// Billing result must observe aggregated usage across turns and raw upstream model without false conflict.
	require.Equal(t, "req-turn-2", result.RequestID)
	require.Equal(t, 350, result.Usage.InputTokens)
	require.Equal(t, 75, result.Usage.OutputTokens)
	require.Equal(t, "gpt-5.4", result.UpstreamResponseModel)
	require.False(t, result.UpstreamResponseModelConflict)
	require.False(t, result.Stream)
}

func TestForwardOpenAICodexVideoReadRejectsIneligibleBeforeUpload(t *testing.T) {
	gin.SetMode(gin.TestMode)

	videoBytes := testVideoMP4Bytes()
	const stagedFileID = "file-11223344556677889900aabb"

	newReqBody := func(model string) []byte {
		return []byte(`{
			"model": "` + model + `",
			"tools": [{"type": "video_read", "execution": "server"}],
			"input": [{
				"type": "message",
				"role": "user",
				"content": [
					{"type": "input_text", "text": "Check clip."},
					{"type": "input_video_reference", "execution": "server", "file_id": "` + stagedFileID + `"}
				]
			}]
		}`)
	}

	t.Run("spark model rejected before upload", func(t *testing.T) {
		upstream := &scriptedVideoUpstream{
			handler: func(req *http.Request, _ []byte, _ int) (*http.Response, error) {
				t.Fatalf("unexpected upstream request: %s %s", req.Method, req.URL.String())
				return nil, nil
			},
		}
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
		account := &domain.Account{
			ID:       10,
			Platform: domain.PlatformOpenAI,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token":       "tok",
				"chatgpt_account_id": "acct_10",
			},
		}
		body := newReqBody("gpt-5.3-codex-spark")
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
		req = req.WithContext(openaivideo.WithFile(req.Context(), stagedFileID, videoBytes))
		c.Request = req

		_, err := svc.Forward(req.Context(), c, account, body)
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Empty(t, upstream.snapshot())
	})

	t.Run("apikey account rejected with 422 before upload", func(t *testing.T) {
		upstream := &scriptedVideoUpstream{
			handler: func(req *http.Request, _ []byte, _ int) (*http.Response, error) {
				t.Fatalf("unexpected upstream request: %s %s", req.Method, req.URL.String())
				return nil, nil
			},
		}
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
		account := &domain.Account{
			ID:          11,
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-test"},
		}
		body := newReqBody("gpt-5.4")
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
		req = req.WithContext(openaivideo.WithFile(req.Context(), stagedFileID, videoBytes))
		c.Request = req

		_, err := svc.Forward(req.Context(), c, account, body)
		require.Error(t, err)
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		require.Empty(t, upstream.snapshot())
	})

	t.Run("redirect on file create fails without following", func(t *testing.T) {
		upstream := &scriptedVideoUpstream{
			handler: func(_ *http.Request, _ []byte, _ int) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusTemporaryRedirect,
					Header:     http.Header{"Location": []string{"https://evil.example.com/steal"}},
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			},
		}
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
		account := &domain.Account{
			ID:       12,
			Platform: domain.PlatformOpenAI,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token":       "tok",
				"chatgpt_account_id": "acct_12",
			},
		}
		body := newReqBody("gpt-5.4")
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
		req = req.WithContext(openaivideo.WithFile(req.Context(), stagedFileID, videoBytes))
		c.Request = req

		_, err := svc.Forward(req.Context(), c, account, body)
		require.Error(t, err)
		require.Equal(t, http.StatusBadGateway, rec.Code)
		require.Len(t, upstream.snapshot(), 1)
	})

	t.Run("partial usage returned when mcp view fails after turn 1", func(t *testing.T) {
		const remoteFileID = "file_remote_partial_1"
		upstream := &scriptedVideoUpstream{
			handler: func(req *http.Request, _ []byte, _ int) (*http.Response, error) {
				switch {
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body: io.NopCloser(strings.NewReader(
							`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`,
						)),
					}, nil
				case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
					return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
				case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`)),
					}, nil
				case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
					sse := "event: response.completed\n" +
						`data: {"type":"response.completed","response":{"id":"resp_partial_1","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"fc_1","type":"function_call","call_id":"call_vr_1","name":"video_read","arguments":"{\"start\":0,\"end\":2,\"fps\":1}"}],"usage":{"input_tokens":150,"input_tokens_details":{"cached_tokens":50},"output_tokens":35,"total_tokens":185}}}` + "\n\n"
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "X-Request-Id": []string{"req-partial-1"}},
						Body:       io.NopCloser(strings.NewReader(sse)),
					}, nil
				case req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp":
					return &http.Response{
						StatusCode: http.StatusBadGateway,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"error":"mcp down"}`)),
					}, nil
				}
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL.String())
				return nil, nil
			},
		}
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
		account := &domain.Account{
			ID:       13,
			Platform: domain.PlatformOpenAI,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token":       "tok",
				"chatgpt_account_id": "acct_13",
			},
		}
		body := newReqBody("gpt-5.4")
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
		req = req.WithContext(openaivideo.WithFile(req.Context(), stagedFileID, videoBytes))
		c.Request = req

		result, err := svc.Forward(req.Context(), c, account, body)
		require.Error(t, err)
		require.Equal(t, http.StatusBadGateway, rec.Code)
		require.NotNil(t, result, "already-consumed turn 1 tokens must be returned for billing")
		require.Equal(t, 150, result.Usage.InputTokens)
		require.Equal(t, 50, result.Usage.CacheReadInputTokens)
		require.Equal(t, 35, result.Usage.OutputTokens)
		require.Equal(t, "resp_partial_1", result.ResponseID)
	})
}

func TestCodexVideoReadBridgeChannelErrorFailsClosedAndRateLimitPreservesOptIn(t *testing.T) {
	gid := int64(501)
	group := &domain.Group{ID: gid, Platform: domain.PlatformOpenAI, Status: domain.StatusActive}
	apiKey := &domain.APIKey{ID: 1, GroupID: &gid, Group: group}

	t.Run("channel lookup error fails closed even when global flag is true", func(t *testing.T) {
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = true
		chSvc := routing.NewChannelService(&videoBridgeTestChannelRepo{listErr: errors.New("db down")}, nil, nil, nil)
		svc := &OpenAIGatewayService{cfg: cfg, channelService: chSvc}

		require.False(t, svc.IsCodexVideoReadBridgeEnabled(context.Background(), nil, apiKey))
		require.False(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(context.Background(), apiKey))
	})

	t.Run("transient rate limit on opted-in account keeps api-key feature gate enabled", func(t *testing.T) {
		cfg := &config.Config{}
		cfg.Gateway.CodexVideoReadBridgeEnabled = false
		resetAt := time.Now().Add(5 * time.Minute)
		repo := &videoBridgeTestAccountRepo{
			accounts: []domain.Account{{
				ID:               88,
				Platform:         domain.PlatformOpenAI,
				Type:             domain.AccountTypeOAuth,
				Status:           domain.StatusActive,
				Schedulable:      true,
				GroupIDs:         []int64{gid},
				RateLimitResetAt: &resetAt,
				Credentials:      map[string]any{"access_token": "tok", "chatgpt_account_id": "acct_88"},
				Extra:            map[string]any{"codex_video_read_bridge": true},
			}},
		}
		svc := &OpenAIGatewayService{cfg: cfg, accountRepo: repo}
		require.False(t, repo.accounts[0].IsSchedulable(), "precondition: account is transiently rate-limited")
		require.True(t, svc.IsCodexVideoReadBridgeEnabledForAPIKey(context.Background(), apiKey))
	})
}

func TestCodexVideoReadBridgeIncrementalSSEDefaultReasoningAndClientModel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const stagedFileID = "file-00112233445566778899ccdd"
	const remoteFileID = "file_remote_inc_1"
	videoBytes := testVideoMP4Bytes()

	var codexTurn int
	var codexBodies [][]byte
	var mu sync.Mutex

	newOpenEndedSSEResponse := func(ssePayload string, reqID string) *http.Response {
		pr, pw := io.Pipe()
		go func() {
			_, _ = pw.Write([]byte(ssePayload))
			// Intentionally keep pw open until reader closes pr, verifying that
			// readOpenAIVideoTurnResponseBody stops immediately on terminal SSE event.
		}()
		return &http.Response{
			StatusCode: http.StatusOK,
			Header: http.Header{
				"Content-Type": []string{"text/event-stream; charset=utf-8"},
				"X-Request-Id": []string{reqID},
			},
			Body: pr,
		}
	}

	upstream := &scriptedVideoUpstream{
		handler: func(req *http.Request, body []byte, _ int) (*http.Response, error) {
			switch {
			case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"status":"success","file_id":"` + remoteFileID + `","upload_url":"https://upload.blob.core.windows.net/videos/clip.mp4?sig=token"}`)),
				}, nil
			case req.Method == http.MethodPut && req.URL.Host == "upload.blob.core.windows.net":
				return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
			case req.Method == http.MethodPost && req.URL.String() == "https://chatgpt.com/backend-api/files/"+remoteFileID+"/uploaded":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"status":"success","download_url":"https://files.oaiusercontent.com/clip.mp4"}`)),
				}, nil
			case req.Method == http.MethodPost && req.URL.String() == appsettings.ChatgptCodexURL:
				mu.Lock()
				codexTurn++
				turn := codexTurn
				codexBodies = append(codexBodies, append([]byte(nil), body...))
				mu.Unlock()
				if turn == 1 {
					sse := "event: response.completed\n" +
						`data: {"type":"response.completed","response":{"id":"resp_inc_1","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"rs_1","type":"reasoning","encrypted_content":"enc_default_1","summary":[]},{"id":"fc_1","type":"function_call","call_id":"call_vr_1","name":"video_read","arguments":"{\"start\":0,\"end\":1,\"fps\":1}"}],"usage":{"input_tokens":100,"output_tokens":20,"total_tokens":120}}}` + "\n\n"
					return newOpenEndedSSEResponse(sse, "req-inc-1"), nil
				}
				sse := "event: response.completed\n" +
					`data: {"type":"response.completed","response":{"id":"resp_inc_2","object":"response","status":"completed","model":"gpt-5.4","output":[{"id":"msg_1","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"done"}]}],"usage":{"input_tokens":200,"output_tokens":25,"total_tokens":225}}}` + "\n\n"
				return newOpenEndedSSEResponse(sse, "req-inc-2"), nil
			case req.URL.String() == "https://chatgpt.com/backend-api/ps/mcp":
				if req.Method == http.MethodDelete {
					return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
				}
				switch gjson.GetBytes(body, "method").String() {
				case "initialize":
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}, "Mcp-Session-Id": []string{"mcp-inc"}},
						Body:       io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`)),
					}, nil
				case "notifications/initialized":
					return &http.Response{StatusCode: http.StatusAccepted, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
				case "tools/call":
					raw, _ := json.Marshal(map[string]any{
						"jsonrpc": "2.0",
						"id":      1,
						"result": map[string]any{
							"isError": false,
							"content": []map[string]any{{"type": "image", "mimeType": "image/png", "data": testVideoFrameBase64}},
						},
					})
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(raw))}, nil
				}
			}
			t.Fatalf("unexpected request: %s %s", req.Method, req.URL.String())
			return nil, nil
		},
	}

	cfg := &config.Config{}
	cfg.Gateway.CodexVideoReadBridgeEnabled = true
	svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
	account := &domain.Account{
		ID:       91,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token":       "tok",
			"chatgpt_account_id": "acct_91",
		},
	}

	// Body omits "reasoning", carries existing "include", and has channel-mapped model "gpt-5.4"
	// while client originally requested "public-video-alias".
	reqBody := []byte(`{
		"model": "gpt-5.4",
		"include": ["web_search_call.action.sources"],
		"tools": [{"type": "video_read", "execution": "server"}],
		"input": [{"type": "message", "role": "user", "content": [
			{"type": "input_text", "text": "inspect"},
			{"type": "input_video_reference", "execution": "server", "file_id": "` + stagedFileID + `"}
		]}]
	}`)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody))
	ctx := openaivideo.WithFile(req.Context(), stagedFileID, videoBytes)
	ctx = openaivideo.WithClientModel(ctx, "public-video-alias")
	c.Request = req.WithContext(ctx)

	doneCh := make(chan struct{})
	var result *domain.OpenAIForwardResult
	var forwardErr error
	go func() {
		defer close(doneCh)
		result, forwardErr = svc.Forward(c.Request.Context(), c, account, reqBody)
	}()

	select {
	case <-doneCh:
	case <-time.After(3 * time.Second):
		t.Fatal("Forward hung waiting for EOF on open-ended Codex SSE stream")
	}

	require.NoError(t, forwardErr)
	require.NotNil(t, result)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "public-video-alias", gjson.GetBytes(rec.Body.Bytes(), "model").String())
	require.Len(t, result.TurnUsages, 2)
	require.Equal(t, 100, result.TurnUsages[0].InputTokens)
	require.Equal(t, 200, result.TurnUsages[1].InputTokens)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, codexBodies, 2)
	for i, b := range codexBodies {
		var includes []string
		for _, item := range gjson.GetBytes(b, "include").Array() {
			includes = append(includes, item.String())
		}
		require.Contains(t, includes, "web_search_call.action.sources", "turn %d must preserve client include", i+1)
		require.Contains(t, includes, "reasoning.encrypted_content", "turn %d must include reasoning.encrypted_content even without explicit reasoning config", i+1)
	}
	require.Equal(t, "enc_default_1", gjson.GetBytes(codexBodies[1], "input.1.encrypted_content").String())
}
