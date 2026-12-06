package testutil

import (
	"context"
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type TempUnschedScopeRepoStub struct {
	ModelNotFoundAccountRepoStub
	TempReasons []string `json:"-" yaml:"-"`
	ErrorCalls  int      `json:"-" yaml:"-"`
}

func (r *TempUnschedScopeRepoStub) SetError(context.Context, int64, string) error {
	r.ErrorCalls++
	return nil
}

func (r *TempUnschedScopeRepoStub) SetTempUnschedulable(_ context.Context, _ int64, _ time.Time, reason string) error {
	r.TempCalls++
	r.TempReasons = append(r.TempReasons, reason)
	return nil
}

func NewTempUnschedScopeAccount(scope string, extra map[string]any) *domain.Account {
	rule := map[string]any{
		"error_code":       float64(http.StatusServiceUnavailable),
		"keywords":         []any{"unavailable"},
		"duration_minutes": float64(10),
	}
	if scope != "" {
		rule["scope"] = scope
	}
	for k, v := range extra {
		rule[k] = v
	}
	return &domain.Account{
		ID:          202,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"temp_unschedulable_enabled": true,
			"temp_unschedulable_rules":   []any{rule},
		},
	}
}

var (
	TempUnschedScope401Body         = []byte(`{"error":{"message":"unauthorized"}}`)
	TempUnschedScopeRevoked401Body  = []byte(`{"error":{"code":"token_revoked","message":"unauthorized"}}`)
	TempUnschedScopeDetail401Body   = []byte(`{"detail":"Unauthorized"}`)
	TempUnschedScopePrevious401Mark = `{"status_code":401,"until_unix":1735689600}`
)

func tempUnschedScope401Rule(scope string) map[string]any {
	rule := map[string]any{
		"error_code":       float64(http.StatusUnauthorized),
		"keywords":         []any{"unauthorized"},
		"duration_minutes": float64(10),
	}
	if scope != "" {
		rule["scope"] = scope
	}
	return rule
}

func NewTempUnschedScope401Account(platform string, scopes ...string) *domain.Account {
	account := NewTempUnschedScopeAccount("", nil)
	account.Platform = platform
	rules := make([]any, 0, len(scopes))
	for _, scope := range scopes {
		rules = append(rules, tempUnschedScope401Rule(scope))
	}
	account.Credentials["temp_unschedulable_rules"] = rules
	return account
}
