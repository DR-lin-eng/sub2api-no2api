package testutil

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type BedrockErrorRepoStub struct {
	TempUnschedScopeRepoStub
	ErrorMessages []string    `json:"-" yaml:"-"`
	RateLimitedAt []time.Time `json:"-" yaml:"-"`
}

func (r *BedrockErrorRepoStub) SetError(_ context.Context, _ int64, msg string) error {
	r.ErrorCalls++
	r.ErrorMessages = append(r.ErrorMessages, msg)
	return nil
}

func (r *BedrockErrorRepoStub) SetRateLimited(_ context.Context, _ int64, resetAt time.Time) error {
	r.RateLimitedAt = append(r.RateLimitedAt, resetAt)
	return nil
}

func NewBedrockErrorTestAccount(rules ...map[string]any) *domain.Account {
	account := &domain.Account{
		ID:          77,
		Name:        "bedrock-error-test",
		Platform:    domain.PlatformAnthropic,
		Type:        domain.AccountTypeBedrock,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"auth_mode":  "apikey",
			"api_key":    "bedrock-key",
			"aws_region": "us-east-1",
		},
	}
	if len(rules) > 0 {
		raw := make([]any, 0, len(rules))
		for _, rule := range rules {
			raw = append(raw, rule)
		}
		account.Credentials["temp_unschedulable_enabled"] = true
		account.Credentials["temp_unschedulable_rules"] = raw
	}
	return account
}
