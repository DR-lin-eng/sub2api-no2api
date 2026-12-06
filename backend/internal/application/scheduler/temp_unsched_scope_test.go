//go:build unit

package scheduler

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

var tempUnschedScopeBody = []byte(`{"error":{"message":"upstream unavailable"}}`)

func TestGetTempUnschedulableRules_ParsesScope(t *testing.T) {
	mk := func(keyword string, scope any) map[string]any {
		rule := map[string]any{
			"error_code":       float64(http.StatusServiceUnavailable),
			"keywords":         []any{keyword},
			"duration_minutes": float64(1),
		}
		if scope != nil {
			rule["scope"] = scope
		}
		return rule
	}
	account := &domain.Account{Credentials: map[string]any{
		"temp_unschedulable_rules": []any{
			mk("a", "account"),
			mk("b", " Model "),
			mk("c", "whatever"),
			mk("d", nil),
		},
	}}

	rules := account.GetTempUnschedulableRules()

	require.Len(t, rules, 4)
	require.Equal(t, domain.TempUnschedScopeAccount, rules[0].Scope)
	require.Equal(t, domain.TempUnschedScopeModel, rules[1].Scope, "大小写与首尾空白应被归一化")
	require.Empty(t, rules[2].Scope, "未知取值视为未设置")
	require.Empty(t, rules[3].Scope)
}

func TestTempUnschedRuleUsesModelScope(t *testing.T) {
	cases := []struct {
		name   string
		scope  string
		model  string
		status int
		want   bool
	}{
		{"缺省 模型已知 非401 走模型级", "", "gpt-5.4", http.StatusServiceUnavailable, true},
		{"缺省 401 走账号级", "", "gpt-5.4", http.StatusUnauthorized, false},
		{"缺省 模型未知 走账号级", "", "", http.StatusServiceUnavailable, false},
		{"显式账号级 模型已知 仍账号级", domain.TempUnschedScopeAccount, "gpt-5.4", http.StatusServiceUnavailable, false},
		{"显式模型级 401 仍模型级", domain.TempUnschedScopeModel, "gpt-5.4", http.StatusUnauthorized, true},
		{"显式模型级 模型未知 兜底账号级", domain.TempUnschedScopeModel, "  ", http.StatusServiceUnavailable, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tempUnschedRuleUsesModelScope(domain.TempUnschedulableRule{Scope: tc.scope}, tc.model, tc.status)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestHandleTempUnschedulable_ExplicitAccountScopePausesWholeAccountWithKnownModel(t *testing.T) {
	repo := &testutil.TempUnschedScopeRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.NewTempUnschedScopeAccount(domain.TempUnschedScopeAccount, nil)

	handled := svc.HandleTempUnschedulable(context.Background(), account, http.StatusServiceUnavailable, tempUnschedScopeBody, "gpt-5.4")

	require.True(t, handled)
	require.Equal(t, 1, repo.TempCalls)
	require.Empty(t, repo.ModelRateLimitCalls)

	var state domain.TempUnschedState
	require.NoError(t, json.Unmarshal([]byte(repo.TempReasons[0]), &state))
	require.Equal(t, domain.TempUnschedScopeAccount, state.Scope)
	require.Empty(t, state.Model)
}

func TestCheckErrorPolicy_ExplicitModelScopeKeeps401ModelScoped(t *testing.T) {
	repo := &testutil.TempUnschedScopeRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.NewTempUnschedScopeAccount(domain.TempUnschedScopeModel, map[string]any{
		"error_code": float64(http.StatusUnauthorized),
		"keywords":   []any{"unauthorized"},
	})

	result := svc.CheckErrorPolicy(context.Background(), account, http.StatusUnauthorized,
		[]byte(`{"error":{"message":"unauthorized"}}`), "gpt-5.4")

	require.Equal(t, ErrorPolicyTempUnscheduled, result)
	require.Zero(t, repo.TempCalls, "运营人员显式选了模型级，401 也不应连累整个账号")
	require.Len(t, repo.ModelRateLimitCalls, 1)
	require.Equal(t, "gpt-5.4", repo.ModelRateLimitCalls[0].Scope)

	var state domain.TempUnschedState
	require.NoError(t, json.Unmarshal([]byte(repo.ModelRateLimitCalls[0].Reason), &state))
	require.Equal(t, domain.TempUnschedScopeModel, state.Scope)
	require.Equal(t, "gpt-5.4", state.Model)
	require.Equal(t, http.StatusUnauthorized, state.StatusCode)
}

func TestHandleTempUnschedulable_ExplicitModelScopeFallsBackToAccountWhenModelUnknown(t *testing.T) {
	repo := &testutil.TempUnschedScopeRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.NewTempUnschedScopeAccount(domain.TempUnschedScopeModel, nil)

	handled := svc.HandleTempUnschedulable(context.Background(), account, http.StatusServiceUnavailable, tempUnschedScopeBody)

	require.True(t, handled)
	require.Equal(t, 1, repo.TempCalls)
	require.Empty(t, repo.ModelRateLimitCalls)
}

func TestHandleUpstreamError_ExplicitModelScope401(t *testing.T) {
	t.Run("模型已知 只冷却模型", func(t *testing.T) {
		repo := &testutil.TempUnschedScopeRepoStub{}
		svc := &RateLimitService{accountRepo: repo}
		account := testutil.NewTempUnschedScope401Account(domain.PlatformAnthropic, domain.TempUnschedScopeModel)

		shouldDisable := svc.HandleUpstreamError(context.Background(), account, http.StatusUnauthorized, http.Header{}, testutil.TempUnschedScope401Body, "claude-sonnet-4-5")

		require.True(t, shouldDisable)
		require.Zero(t, repo.ErrorCalls)
		require.Zero(t, repo.TempCalls)
		require.Len(t, repo.ModelRateLimitCalls, 1)
		require.Equal(t, "claude-sonnet-4-5", repo.ModelRateLimitCalls[0].Scope)
	})

	t.Run("模型未知 按账号级规则走认证错误处理", func(t *testing.T) {
		repo := &testutil.TempUnschedScopeRepoStub{}
		svc := &RateLimitService{accountRepo: repo}
		account := testutil.NewTempUnschedScope401Account(domain.PlatformAnthropic, domain.TempUnschedScopeModel)

		shouldDisable := svc.HandleUpstreamError(context.Background(), account, http.StatusUnauthorized, http.Header{}, testutil.TempUnschedScope401Body)

		require.True(t, shouldDisable)
		require.Equal(t, 1, repo.ErrorCalls)
		require.Empty(t, repo.ModelRateLimitCalls)
	})
}

func TestCheckErrorPolicy_401FollowsTempUnschedScope(t *testing.T) {
	cases := []struct {
		name        string
		scope       string
		body        []byte
		oauth       bool
		previous401 bool
		want        domain.ErrorPolicyResult
		wantModel   bool
		wantTemp    bool
	}{
		{name: "显式模型级 不参与重复 401 升级", scope: domain.TempUnschedScopeModel, previous401: true, want: ErrorPolicyTempUnscheduled, wantModel: true},
		{name: "缺省 第二次 401 升级", previous401: true, want: ErrorPolicyNone},
		{name: "显式模型级 token_revoked 按账号暂停", scope: domain.TempUnschedScopeModel, body: testutil.TempUnschedScopeRevoked401Body, want: ErrorPolicyTempUnscheduled, wantTemp: true},
		{name: "显式模型级 detail Unauthorized 按账号暂停", scope: domain.TempUnschedScopeModel, body: testutil.TempUnschedScopeDetail401Body, want: ErrorPolicyTempUnscheduled, wantTemp: true},
		{name: "显式模型级 OAuth 按账号暂停", scope: domain.TempUnschedScopeModel, oauth: true, want: ErrorPolicyTempUnscheduled, wantTemp: true},
		{name: "显式模型级 凭据级第二次 401 升级", scope: domain.TempUnschedScopeModel, body: testutil.TempUnschedScopeDetail401Body, previous401: true, want: ErrorPolicyNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &testutil.TempUnschedScopeRepoStub{}
			svc := &RateLimitService{accountRepo: repo}
			account := testutil.NewTempUnschedScope401Account(domain.PlatformOpenAI, tc.scope)
			if tc.oauth {
				account.Type = domain.AccountTypeOAuth
			}
			if tc.previous401 {
				account.TempUnschedulableReason = testutil.TempUnschedScopePrevious401Mark
			}
			body := tc.body
			if body == nil {
				body = testutil.TempUnschedScope401Body
			}

			result := svc.CheckErrorPolicy(context.Background(), account, http.StatusUnauthorized, body, "gpt-5.4")

			require.Equal(t, tc.want, result)
			require.Equal(t, tc.wantTemp, repo.TempCalls == 1, "SetTempUnschedulable=%d", repo.TempCalls)
			require.Equal(t, tc.wantModel, len(repo.ModelRateLimitCalls) == 1)
		})
	}
}
