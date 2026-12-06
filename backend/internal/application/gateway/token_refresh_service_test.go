//go:build unit

package gateway

import (
	"context"
	"time"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type tokenRefresherStub struct {
	credentials map[string]any
	err         error
	calls       int
}

func (r *tokenRefresherStub) Refresh(ctx context.Context, account *domain.Account) (map[string]any, error) {
	r.calls++
	if r.err != nil {
		return nil, r.err
	}
	return r.credentials, nil
}

func (r *tokenRefresherStub) NeedsRefresh(account *domain.Account, refreshWindowDuration time.Duration) bool {
	return true
}

func (r *tokenRefresherStub) CanRefresh(account *domain.Account) bool {
	return true
}

func (r *tokenRefresherStub) CacheKey(account *domain.Account) string {
	return "test:stub:" + account.Platform
}
