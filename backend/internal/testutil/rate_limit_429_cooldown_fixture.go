package testutil

import (
	"context"
	"time"
)

type RateLimit429AccountRepoStub struct {
	MockAccountRepoForGemini
	RateLimitCalls     int       `json:"-" yaml:"-"`
	LastRateLimitID    int64     `json:"-" yaml:"-"`
	LastRateLimitReset time.Time `json:"-" yaml:"-"`
}

func (r *RateLimit429AccountRepoStub) SetRateLimited(_ context.Context, id int64, resetAt time.Time) error {
	r.RateLimitCalls++
	r.LastRateLimitID = id
	r.LastRateLimitReset = resetAt
	return nil
}
