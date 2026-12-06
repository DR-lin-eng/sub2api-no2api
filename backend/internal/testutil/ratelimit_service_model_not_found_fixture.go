package testutil

import (
	"context"
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type modelNotFoundRateLimitCall struct {
	AccountID int64     `json:"-" yaml:"-"`
	Scope     string    `json:"-" yaml:"-"`
	ResetAt   time.Time `json:"-" yaml:"-"`
	Reason    string    `json:"-" yaml:"-"`
}

type ModelNotFoundAccountRepoStub struct {
	MockAccountRepoForGemini
	TempCalls           int                          `json:"-" yaml:"-"`
	ModelRateLimitCalls []modelNotFoundRateLimitCall `json:"-" yaml:"-"`
	ModelRateLimitErr   error                        `json:"-" yaml:"-"`
}

func (r *ModelNotFoundAccountRepoStub) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	r.TempCalls++
	return nil
}

func (r *ModelNotFoundAccountRepoStub) SetModelRateLimit(ctx context.Context, id int64, scope string, resetAt time.Time, reason ...string) error {
	call := modelNotFoundRateLimitCall{
		AccountID: id,
		Scope:     scope,
		ResetAt:   resetAt,
	}
	if len(reason) > 0 {
		call.Reason = reason[0]
	}
	r.ModelRateLimitCalls = append(r.ModelRateLimitCalls, call)
	return r.ModelRateLimitErr
}

func OpenAIModelNotFoundTempAccount() *domain.Account {
	return &domain.Account{
		ID:          101,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"temp_unschedulable_enabled": true,
			"temp_unschedulable_rules": []any{
				map[string]any{
					"error_code":       float64(http.StatusNotFound),
					"keywords":         []any{"not found"},
					"duration_minutes": float64(10),
				},
			},
		},
	}
}

func OpenAICodexPlanGatedOAuthAccount() *domain.Account {
	return &domain.Account{
		ID:          202,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{},
	}
}
