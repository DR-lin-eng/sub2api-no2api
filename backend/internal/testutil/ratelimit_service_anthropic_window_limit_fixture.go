package testutil

import (
	"context"
	"time"
)

type AnthropicWindowLimitRepo struct {
	MockAccountRepoForGemini
	RateLimitCalls          int            `json:"-" yaml:"-"`
	TempUnschedCalls        int            `json:"-" yaml:"-"`
	LastRateLimitReset      time.Time      `json:"-" yaml:"-"`
	ModelRateLimitCalls     int            `json:"-" yaml:"-"`
	LastModelRateLimitScope string         `json:"-" yaml:"-"`
	LastModelRateLimitReset time.Time      `json:"-" yaml:"-"`
	SessionWindowCalls      int            `json:"-" yaml:"-"`
	LastExtraUpdates        map[string]any `json:"-" yaml:"-"`
}

func (r *AnthropicWindowLimitRepo) SetRateLimited(_ context.Context, _ int64, resetAt time.Time) error {
	r.RateLimitCalls++
	r.LastRateLimitReset = resetAt
	return nil
}

func (r *AnthropicWindowLimitRepo) SetTempUnschedulable(_ context.Context, _ int64, _ time.Time, _ string) error {
	r.TempUnschedCalls++
	return nil
}

func (r *AnthropicWindowLimitRepo) SetModelRateLimit(_ context.Context, _ int64, scope string, resetAt time.Time, _ ...string) error {
	r.ModelRateLimitCalls++
	r.LastModelRateLimitScope = scope
	r.LastModelRateLimitReset = resetAt
	return nil
}

func (r *AnthropicWindowLimitRepo) UpdateSessionWindow(_ context.Context, _ int64, _, _ *time.Time, _ string) error {
	r.SessionWindowCalls++
	return nil
}

func (r *AnthropicWindowLimitRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	r.LastExtraUpdates = updates
	return nil
}
