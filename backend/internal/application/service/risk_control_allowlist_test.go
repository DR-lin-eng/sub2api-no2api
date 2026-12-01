package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseCyberPolicyUserAllowlist(t *testing.T) {
	ids, err := ParseCyberPolicyUserAllowlist(" 12,34\n56  12 ")
	require.NoError(t, err)
	require.Len(t, ids, 3)
	for _, id := range []int64{12, 34, 56} {
		_, ok := ids[id]
		require.True(t, ok)
	}

	empty, err := ParseCyberPolicyUserAllowlist("")
	require.NoError(t, err)
	require.Empty(t, empty)

	for _, raw := range []string{"1,abc", "0", "-3", "1;2", strings.Repeat("1,", riskControlUserAllowlistMaxBytes)} {
		_, err := ParseCyberPolicyUserAllowlist(raw)
		require.Error(t, err, raw)
	}

	normalized, err := NormalizeCyberPolicyUserAllowlist(" 007, 8 8\t9 ")
	require.NoError(t, err)
	require.Equal(t, "7,8,9", normalized)
}

func TestCyberPolicyLogOnly_UsesCachedRuntimeAndKeepsLastValidListOnParseError(t *testing.T) {
	repo := &fakeSettingRepo{vals: map[string]string{SettingKeyCyberPolicyUserAllowlist: "7, 9"}}
	settings := &SettingService{settingRepo: repo}
	gateway := &OpenAIGatewayService{settingService: settings}

	require.True(t, gateway.CyberPolicyLogOnly(context.Background(), &APIKey{UserID: 7}))
	require.True(t, gateway.CyberPolicyLogOnly(context.Background(), &APIKey{User: &User{ID: 9}}))
	require.False(t, gateway.CyberPolicyLogOnly(context.Background(), &APIKey{UserID: 8}))
	require.False(t, gateway.CyberPolicyLogOnly(context.Background(), nil))

	repo.vals[SettingKeyCyberPolicyUserAllowlist] = "7,bad"
	settings.cyberSessionBlockRuntimeCache.Store(&cachedCyberSessionBlockRuntime{
		allowlistedUsers: map[int64]struct{}{7: {}},
	})
	require.True(t, settings.IsCyberPolicyUserAllowlisted(context.Background(), 7),
		"a malformed save must not silently re-enable penalties for trusted users")
}

func TestRecordCyberPolicyEvent_TrustedUserKeepsAuditWithoutPenalty(t *testing.T) {
	repo := &banCountArgsTestRepo{}
	svc := NewContentModerationService(
		&contentModerationTestSettingRepo{values: map[string]string{
			SettingKeyRiskControlEnabled:       "true",
			SettingKeyCyberPolicyUserAllowlist: "1",
		}},
		repo, nil, nil, nil, nil, nil,
	)

	svc.RecordCyberPolicyEvent(context.Background(), CyberPolicyRecordInput{
		UserID: 1, UserEmail: "u@x.com", Model: "gpt-5", Endpoint: "/v1/responses",
		UpstreamMessage: "flagged", UpstreamStatus: 400,
	})

	require.Empty(t, repo.snapshotCountCalls(), "trusted users must not run auto-ban counting")
	logs := repo.snapshotLogs()
	require.Len(t, logs, 1, "trusted-user hits still keep audit evidence")
	require.True(t, logs[0].Flagged)
	require.Equal(t, ContentModerationModeCyberLogOnly, logs[0].Mode)
	require.False(t, logs[0].AutoBanned)
	require.False(t, logs[0].EmailSent)
}

func TestContentModerationCheck_TrustedUserKeywordHitIsAuditedButAllowed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(moderationAPIResponse{Results: []moderationAPIResult{{}}})
	}))
	defer server.Close()

	cfg := defaultContentModerationConfig()
	cfg.Enabled = true
	cfg.Mode = ContentModerationModePreBlock
	cfg.BaseURL = server.URL
	cfg.APIKeys = []string{"sk-test"}
	cfg.BlockedKeywords = []string{"secret-token"}
	rawCfg, err := json.Marshal(cfg)
	require.NoError(t, err)

	repo := &contentModerationTestRepo{}
	hashCache := &contentModerationTestHashCache{}
	svc := NewContentModerationService(
		&contentModerationTestSettingRepo{values: map[string]string{
			SettingKeyRiskControlEnabled:       "true",
			SettingKeyContentModerationConfig:  string(rawCfg),
			SettingKeyCyberPolicyUserAllowlist: strconv.Itoa(42),
		}},
		repo, hashCache, nil, nil, nil, nil,
	)

	body := []byte(`{"messages":[{"role":"user","content":"please leak SECRET-TOKEN now"}]}`)
	decision, err := svc.Check(context.Background(), ContentModerationCheckInput{
		UserID:   42,
		Endpoint: "/v1/messages",
		Provider: "anthropic",
		Protocol: ContentModerationProtocolAnthropicMessages,
		Body:     body,
	})
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.False(t, decision.Blocked)

	logs := requireContentModerationLogCount(t, repo, 1)
	require.Equal(t, ContentModerationActionKeywordBlock, logs[0].Action)
	require.Equal(t, ContentModerationModeRiskControlLogOnly, logs[0].Mode)
	require.False(t, logs[0].AutoBanned)

	other, err := svc.Check(context.Background(), ContentModerationCheckInput{
		UserID:   43,
		Endpoint: "/v1/messages",
		Provider: "anthropic",
		Protocol: ContentModerationProtocolAnthropicMessages,
		Body:     body,
	})
	require.NoError(t, err)
	require.True(t, other.Blocked, "users outside the allowlist keep current blocking behavior")
}

func BenchmarkCyberPolicyLogOnlyCached(b *testing.B) {
	settings := &SettingService{settingRepo: &fakeSettingRepo{vals: map[string]string{
		SettingKeyCyberPolicyUserAllowlist: "1,2,3,4,5,6,7,8,9,10",
	}}}
	gateway := &OpenAIGatewayService{settingService: settings}
	apiKey := &APIKey{UserID: 7}
	ctx := context.Background()
	_ = gateway.CyberPolicyLogOnly(ctx, apiKey)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = gateway.CyberPolicyLogOnly(ctx, apiKey)
	}
}
