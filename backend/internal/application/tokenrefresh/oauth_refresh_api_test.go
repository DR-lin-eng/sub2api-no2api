//go:build unit

package tokenrefresh

import (
	"context"
	"time"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// refreshAPIExecutorStub implements OAuthRefreshExecutor for tests.
type refreshAPIExecutorStub struct {
	needsRefresh     bool
	cannotRefresh    bool
	credentials      map[string]any
	err              error
	refreshCalls     int
	canRefresh       func(*domain.Account) bool
	onRefresh        func()
	onRefreshContext func(context.Context)
	delay            time.Duration
}

func (e *refreshAPIExecutorStub) Refresh(ctx context.Context, _ *domain.Account) (map[string]any, error) {
	e.refreshCalls++
	if e.delay > 0 {
		time.Sleep(e.delay)
	}
	if e.onRefresh != nil {
		e.onRefresh()
	}
	if e.onRefreshContext != nil {
		e.onRefreshContext(ctx)
	}
	if e.err != nil {
		return nil, e.err
	}
	return e.credentials, nil
}

func (e *refreshAPIExecutorStub) NeedsRefresh(_ *domain.Account, _ time.Duration) bool {
	return e.needsRefresh
}

func (e *refreshAPIExecutorStub) CanRefresh(account *domain.Account) bool {
	if e.cannotRefresh {
		return false
	}
	if e.canRefresh != nil {
		return e.canRefresh(account)
	}
	return true
}

func (e *refreshAPIExecutorStub) CacheKey(account *domain.Account) string {
	return "test:api:" + account.Platform
}
