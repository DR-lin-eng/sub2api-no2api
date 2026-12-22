//go:build unit

package cnprovider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	moduleegress "github.com/DR-lin-eng/sub2api-no2api/internal/modules/egress"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type cnProbeAccountRepo struct {
	ports.AccountRepository
	updates map[string]any
}

func (r *cnProbeAccountRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	r.updates = updates
	return nil
}

type cnProbeRoutedUpstream struct {
	lastReq     *http.Request
	body        string
	route       platformegress.Route
	routedCalls int
	legacyCalls int
}

type blockingCNProbeUpstream struct {
	body    string
	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func newBlockingCNProbeUpstream(body string) *blockingCNProbeUpstream {
	return &blockingCNProbeUpstream{
		body:    body,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (u *blockingCNProbeUpstream) Do(*http.Request, string, int64, int) (*http.Response, error) {
	return nil, fmt.Errorf("legacy Do must not be used")
}

func (u *blockingCNProbeUpstream) DoWithTLS(*http.Request, string, int64, int, *tlsfingerprint.Profile) (*http.Response, error) {
	return nil, fmt.Errorf("legacy DoWithTLS must not be used")
}

func (u *blockingCNProbeUpstream) DoRoute(*http.Request, platformegress.Route, int64, int) (*http.Response, error) {
	u.calls.Add(1)
	u.once.Do(func() { close(u.entered) })
	<-u.release
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(u.body)),
	}, nil
}

func (u *blockingCNProbeUpstream) DoWithTLSRoute(req *http.Request, route platformegress.Route, accountID int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.DoRoute(req, route, accountID, concurrency)
}

func (u *cnProbeRoutedUpstream) response() *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(u.body)),
	}
}

func (u *cnProbeRoutedUpstream) Do(_ *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.legacyCalls++
	return nil, fmt.Errorf("legacy Do must not be used")
}

func (u *cnProbeRoutedUpstream) DoWithTLS(_ *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	u.legacyCalls++
	return nil, fmt.Errorf("legacy DoWithTLS must not be used")
}

func (u *cnProbeRoutedUpstream) DoRoute(req *http.Request, route platformegress.Route, _ int64, _ int) (*http.Response, error) {
	u.routedCalls++
	u.lastReq = req
	u.route = route
	return u.response(), nil
}

func (u *cnProbeRoutedUpstream) DoWithTLSRoute(_ *http.Request, route platformegress.Route, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	u.routedCalls++
	u.route = route
	return u.response(), nil
}

func TestCNProviderSyncProtocolDefaultsAndNativeResponses(t *testing.T) {
	mk := func(platform, protocol string) *domain.Account {
		credentials := map[string]any{"api_key": "key"}
		if protocol != "" {
			credentials["api_protocol"] = protocol
		}
		return &domain.Account{Platform: platform, Type: domain.AccountTypeAPIKey, Credentials: credentials}
	}

	require.Equal(t, domain.APIProtocolChatCompletions, mk(domain.PlatformKimi, "").GetAPIProtocol())
	require.Equal(t, domain.APIProtocolAdaptive, mk(domain.PlatformOpenCodeGo, "").GetAPIProtocol())
	require.Equal(t, domain.APIProtocolChatCompletions, mk(domain.PlatformZhipu, domain.APIProtocolResponses).GetAPIProtocol())
	for _, platform := range []string{domain.PlatformKimi, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo} {
		require.True(t, mk(platform, domain.APIProtocolResponses).UsesNativeCNResponses(), platform)
	}
	require.False(t, mk(domain.PlatformZhipu, domain.APIProtocolResponses).UsesNativeCNResponses())
}

func TestCNProviderSyncProtocolBaseURLs(t *testing.T) {
	cases := []struct {
		platform, mode, chat, anthropic string
	}{
		{domain.PlatformKimi, domain.AccountModePayG, domain.DefaultKimiPayGBaseURL, domain.DefaultKimiPayGAnthropicBaseURL},
		{domain.PlatformKimi, domain.AccountModeCoding, domain.DefaultKimiCodingBaseURL, domain.DefaultKimiCodingAnthropicBaseURL},
		{domain.PlatformZhipu, domain.AccountModeCoding, domain.DefaultZhipuCodingBaseURL, domain.DefaultZhipuAnthropicBaseURL},
		{domain.PlatformDeepseek, domain.AccountModePayG, domain.DefaultDeepseekBaseURL, domain.DefaultDeepseekAnthropicBaseURL},
		{domain.PlatformMiniMax, domain.AccountModeCoding, domain.DefaultMiniMaxBaseURL, domain.DefaultMiniMaxAnthropicBaseURL},
		{domain.PlatformOpenCodeGo, domain.AccountModeGo, domain.DefaultOpenCodeGoBaseURL, domain.DefaultOpenCodeGoAnthropicBaseURL},
		{domain.PlatformOpenCodeGo, domain.AccountModeZen, domain.DefaultOpenCodeZenBaseURL, domain.DefaultOpenCodeZenAnthropicBaseURL},
	}
	for _, tc := range cases {
		account := &domain.Account{Platform: tc.platform, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
			"api_protocol": domain.APIProtocolAdaptive,
			"account_mode": tc.mode,
		}}
		require.Equal(t, tc.chat, account.GetCNProtocolBaseURL(domain.APIProtocolChatCompletions))
		require.Equal(t, tc.anthropic, account.GetCNProtocolBaseURL(domain.APIProtocolAnthropic))
	}
}

func TestCNProviderSyncProtocolBaseURLOverrides(t *testing.T) {
	adaptive := &domain.Account{Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"api_protocol": domain.APIProtocolAdaptive,
		"base_url":     "https://legacy-chat.example/v1",
		"api_base_urls": map[string]any{
			domain.APIProtocolChatCompletions: "https://adaptive-chat.example/v1",
			domain.APIProtocolAnthropic:       "https://adaptive-anthropic.example",
			domain.APIProtocolResponses:       "https://adaptive-responses.example/v1",
		},
	}}
	require.Equal(t, "https://adaptive-chat.example/v1", adaptive.GetOpenAIBaseURL())
	require.Equal(t, "https://adaptive-chat.example/v1", adaptive.GetCNProtocolBaseURL(domain.APIProtocolChatCompletions))
	require.Equal(t, "https://adaptive-anthropic.example", adaptive.GetAnthropicProtocolBaseURL())
	require.Equal(t, "https://adaptive-responses.example/v1", adaptive.GetCNProtocolBaseURL(domain.APIProtocolResponses))

	fixedAnthropic := &domain.Account{Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"api_protocol": domain.APIProtocolAnthropic,
		"base_url":     "https://fixed-anthropic.example",
		"api_base_urls": map[string]any{
			domain.APIProtocolAnthropic: "https://ignored-adaptive.example",
		},
	}}
	require.Equal(t, "https://fixed-anthropic.example", fixedAnthropic.GetAnthropicProtocolBaseURL())
	require.Equal(t, domain.DefaultKimiPayGBaseURL, fixedAnthropic.GetOpenAIFormatBaseURL())
	require.Equal(t, domain.DefaultKimiPayGBaseURL, fixedAnthropic.GetCNProtocolBaseURL(domain.APIProtocolChatCompletions))
}

func TestCNProviderSyncResponsesURLAndStatelessBody(t *testing.T) {
	require.Equal(t, "https://api.deepseek.com/responses", gatewaycore.BuildOpenAIResponsesURLForPlatform(domain.PlatformDeepseek, domain.DefaultDeepseekBaseURL))
	require.Equal(t, "https://api.kimi.com/coding/v1/responses", gatewaycore.BuildOpenAIResponsesURLForPlatform(domain.PlatformKimi, domain.DefaultKimiCodingBaseURL))

	account := &domain.Account{Platform: domain.PlatformDeepseek, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"api_protocol": domain.APIProtocolResponses,
	}}
	body := []byte(`{"model":"deepseek-v4-pro","store":true,"previous_response_id":"resp_1","input":"hi"}`)
	normalized := gatewaycore.NormalizeNativeCNResponsesRequestBody(account, body)
	require.False(t, gjson.GetBytes(normalized, "store").Bool())
	require.False(t, gjson.GetBytes(normalized, "previous_response_id").Exists())

	mediaBody := []byte(`{"model":"deepseek-v4-pro","store":true,"input":[{"type":"function_call","call_id":"call_image","name":"view_image","arguments":"{}"},{"type":"function_call_output","call_id":"call_image","output":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}]}]}`)
	mediaNormalized := gatewaycore.NormalizeNativeCNResponsesRequestBody(account, mediaBody)
	require.Equal(t, gjson.String, gjson.GetBytes(mediaNormalized, "input.1.output").Type)
	require.NotContains(t, gjson.GetBytes(mediaNormalized, "input.1.output").String(), "data:image/png")
	require.Equal(t, "message", gjson.GetBytes(mediaNormalized, "input.2.type").String())
	require.Equal(t, "user", gjson.GetBytes(mediaNormalized, "input.2.role").String())
	require.Equal(t, "data:image/png;base64,AQID", gjson.GetBytes(mediaNormalized, "input.2.content.1.image_url").String())

	cc := &domain.Account{Platform: domain.PlatformDeepseek, Type: domain.AccountTypeAPIKey}
	require.Equal(t, string(body), string(gatewaycore.NormalizeNativeCNResponsesRequestBody(cc, body)))
}

func TestCNProviderSyncQuotaParsers(t *testing.T) {
	kimi := parseKimiUsageTiers([]byte(`{
		"limits":[{"detail":{"limit":1000,"remaining":600,"resetTime":"2026-09-16T10:00:00Z"}}],
		"usage":{"limit":10000,"remaining":4000,"resetTime":"2026-09-20T00:00:00Z"}
	}`))
	require.Len(t, kimi, 2)
	require.InDelta(t, 40, kimi[0].UsedPercent, 1e-9)
	require.InDelta(t, 60, kimi[1].UsedPercent, 1e-9)

	openCode := parseOpenCodeGoUsageTiers([]byte(`{"usage":{"rolling":{"percent":12.5},"weekly":{"percent":40},"monthly":{"percent":22.2}}}`))
	require.Len(t, openCode, 3)
	require.Equal(t, "monthly", openCode[2].Window)

	updates := CnQuotaExtraUpdates(domain.PlatformOpenCodeGo, openCode, time.Date(2026, 9, 16, 0, 0, 0, 0, time.UTC))
	require.Equal(t, 22.2, updates["opencode_go_monthly_used_percent"])
}

func TestCNProviderSyncBalanceURLs(t *testing.T) {
	require.Equal(t, "https://api.moonshot.cn/v1/users/me/balance", cnBalanceURL(&domain.Account{Platform: domain.PlatformKimi}))
	require.Empty(t, cnBalanceURL(&domain.Account{Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"base_url": "https://relay.example/v1",
	}}))
	require.Empty(t, cnBalanceURL(&domain.Account{Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"api_protocol": domain.APIProtocolAdaptive,
		"base_url":     domain.DefaultKimiPayGBaseURL,
		"api_base_urls": map[string]any{
			domain.APIProtocolChatCompletions: "https://relay.example/v1",
		},
	}}))
	require.Equal(t, "https://api.deepseek.com/user/balance", cnBalanceURL(&domain.Account{Platform: domain.PlatformDeepseek}))
	require.Empty(t, cnBalanceURL(&domain.Account{Platform: domain.PlatformZhipu}))
}

func TestCNProviderProbesUseAccountScopedEgressRoute(t *testing.T) {
	newAccount := func(mode string) *domain.Account {
		return &domain.Account{
			ID:          42,
			Platform:    domain.PlatformKimi,
			Type:        domain.AccountTypeAPIKey,
			Concurrency: 3,
			Credentials: map[string]any{
				"api_key":      "secret",
				"account_mode": mode,
			},
			EgressMode: platformegress.ModeIPv6Pool,
			EgressBinding: &moduleegress.Binding{
				PoolID:     7,
				SourceIPv6: "2001:db8:7::42",
				Status:     moduleegress.BindingStatusActive,
				PoolStatus: moduleegress.PoolStatusActive,
				Version:    2,
			},
		}
	}

	t.Run("quota", func(t *testing.T) {
		repo := &cnProbeAccountRepo{}
		upstream := &cnProbeRoutedUpstream{body: `{"limits":[{"detail":{"limit":100,"remaining":80}}]}`}
		service := NewCNProviderQuotaService(repo, nil, upstream, nil)
		result, err := service.QueryUsageForAccount(context.Background(), newAccount(domain.AccountModeCoding))
		require.NoError(t, err)
		require.True(t, result.Success)
		require.Equal(t, 1, upstream.routedCalls)
		require.Zero(t, upstream.legacyCalls)
		require.Equal(t, platformegress.ModeIPv6Pool, upstream.route.Mode)
		require.Equal(t, "2001:db8:7::42", upstream.route.SourceIPv6)
	})

	t.Run("balance", func(t *testing.T) {
		repo := &cnProbeAccountRepo{}
		upstream := &cnProbeRoutedUpstream{body: `{"code":0,"data":{"available_balance":12.5}}`}
		service := NewCNProviderBalanceService(repo, nil, upstream, nil)
		result, err := service.QueryBalanceForAccount(context.Background(), newAccount(domain.AccountModePayG))
		require.NoError(t, err)
		require.True(t, result.Success)
		require.Equal(t, 1, upstream.routedCalls)
		require.Zero(t, upstream.legacyCalls)
		require.Equal(t, platformegress.ModeIPv6Pool, upstream.route.Mode)
		require.Equal(t, "2001:db8:7::42", upstream.route.SourceIPv6)
	})
}

func TestCNProviderProbeSingleflightCollapsesConcurrentCalls(t *testing.T) {
	account := func(mode string) *domain.Account {
		return &domain.Account{ID: 77, Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
			"api_key": "secret", "account_mode": mode,
		}}
	}

	tests := []struct {
		name string
		body string
	}{
		{
			name: "quota",
			body: `{"limits":[{"detail":{"limit":100,"remaining":80}}]}`,
		},
		{
			name: "balance",
			body: `{"code":0,"data":{"available_balance":12.5}}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			upstream := newBlockingCNProbeUpstream(tc.body)
			var run func(context.Context) error
			if tc.name == "quota" {
				service := NewCNProviderQuotaService(&cnProbeAccountRepo{}, nil, upstream, nil)
				run = func(ctx context.Context) error {
					_, err := service.QueryUsageForAccount(ctx, account(domain.AccountModeCoding))
					return err
				}
			} else {
				service := NewCNProviderBalanceService(&cnProbeAccountRepo{}, nil, upstream, nil)
				run = func(ctx context.Context) error {
					_, err := service.QueryBalanceForAccount(ctx, account(domain.AccountModePayG))
					return err
				}
			}
			result := make(chan error, 1)
			go func() { result <- run(context.Background()) }()
			<-upstream.entered

			const followers = 16
			var joined sync.WaitGroup
			followerErrors := make(chan error, followers)
			joined.Add(followers)
			for range followers {
				go func() {
					defer joined.Done()
					ctx, cancel := context.WithCancel(context.Background())
					cancel()
					followerErrors <- run(ctx)
				}()
			}
			joined.Wait()
			close(followerErrors)
			for err := range followerErrors {
				require.ErrorIs(t, err, context.Canceled)
			}
			require.EqualValues(t, 1, upstream.calls.Load())

			close(upstream.release)
			require.NoError(t, <-result)
			require.EqualValues(t, 1, upstream.calls.Load())
		})
	}
}

func TestMiniMaxMainlandQuotaProbe(t *testing.T) {
	for _, base := range []string{"https://api.minimax.cn/v1", "https://api.minimax.cn/anthropic/", "https://API.MINIMAX.CN:443/v1"} {
		t.Run(base, func(t *testing.T) {
			account := &domain.Account{ID: 12, Platform: domain.PlatformMiniMax, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
				"account_mode": domain.AccountModeCoding, "api_key": "test-plan-key", "base_url": base,
			}}
			repo := &cnProbeAccountRepo{}
			upstream := &cnProbeRoutedUpstream{body: `{
				"base_resp":{"status_code":0},
				"model_remains":[{
					"model_name":"general",
					"current_interval_status":1,
					"current_interval_used_percent":"12.5%",
					"end_time":1810000000000,
					"current_weekly_status":1,
					"current_weekly_used_percent":"67%",
					"weekly_end_time":1810500000000
				}]
			}`}
			probe := NewCNProviderQuotaService(repo, nil, upstream, nil)
			result, err := probe.QueryUsageForAccount(t.Context(), account)
			require.NoError(t, err)
			require.True(t, result.Success)
			require.True(t, result.Persisted)
			require.NotNil(t, upstream.lastReq)
			require.Equal(t, http.MethodGet, upstream.lastReq.Method)
			require.Equal(t, "https://api.minimax.cn/backend/account/token_plan/remains_percent", upstream.lastReq.URL.String())
			require.Equal(t, "Bearer test-plan-key", upstream.lastReq.Header.Get("Authorization"))
			require.Len(t, result.Tiers, 2)
			require.Equal(t, "5h", result.Tiers[0].Window)
			require.Equal(t, 12.5, result.Tiers[0].UsedPercent)
			require.Equal(t, time.UnixMilli(1810000000000).UTC().Format(time.RFC3339), result.Tiers[0].ResetAt)
			require.Equal(t, "weekly", result.Tiers[1].Window)
			require.Equal(t, 67.0, result.Tiers[1].UsedPercent)
			require.Equal(t, time.UnixMilli(1810500000000).UTC().Format(time.RFC3339), result.Tiers[1].ResetAt)
			require.NotEmpty(t, repo.updates)
		})
	}
}

func TestMiniMaxMainlandPlanHostRequiresOfficialAddress(t *testing.T) {
	for _, base := range []string{"https://custom.example/api.minimax.cn", "https://api.minimax.cn.example/v1", "http://api.minimax.cn/v1", "https://relay.example/?target=api.minimax.cn"} {
		account := &domain.Account{Platform: domain.PlatformMiniMax, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"account_mode": domain.AccountModeCoding, "base_url": base}}
		require.Empty(t, account.GetCodingPlanProvider(), base)
	}
}

func TestParseMiniMaxUsageTiersWindowStatus(t *testing.T) {
	weekly := parseMiniMaxUsageTiers([]byte(`{"model_remains":[{
		"model_name":"general",
		"current_interval_status":3,"current_interval_used_percent":"0%",
		"current_weekly_status":2,"current_weekly_used_percent":"100%"
	}]}`))
	require.Len(t, weekly, 1)
	require.Equal(t, "weekly", weekly[0].Window)
	require.Equal(t, 100.0, weekly[0].UsedPercent)
	five := parseMiniMaxUsageTiers([]byte(`{"model_remains":[{
		"model_name":"general",
		"current_interval_status":2,
		"current_weekly_status":3,"current_weekly_used_percent":"15%"
	}]}`))
	require.Len(t, five, 1)
	require.Equal(t, "5h", five[0].Window)
	require.Equal(t, 100.0, five[0].UsedPercent)
	invalid := parseMiniMaxUsageTiers([]byte(`{"model_remains":[{
		"model_name":"general",
		"current_interval_status":1,"current_interval_used_percent":"NaN%",
		"current_weekly_status":1,"current_weekly_used_percent":"N/A"
	}]}`))
	require.Empty(t, invalid)
}
