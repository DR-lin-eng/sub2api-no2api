package testutil

import (
	"context"
	"sync/atomic"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// stubConcurrencyCacheForTest 用于并发服务单元测试的缓存桩
type StubConcurrencyCacheForTest struct {
	AcquireResult        bool  `json:"-" yaml:"-"`
	AcquireErr           error `json:"-" yaml:"-"`
	releaseErr           error
	Concurrency          int `json:"-" yaml:"-"`
	concurrencyErr       error
	WaitAllowed          bool  `json:"-" yaml:"-"`
	WaitErr              error `json:"-" yaml:"-"`
	WaitCount            int   `json:"-" yaml:"-"`
	waitCountErr         error
	LoadBatch            map[int64]*domain.AccountLoadInfo `json:"-" yaml:"-"`
	loadBatchErr         error
	usersLoadBatch       map[int64]*domain.UserLoadInfo
	usersLoadErr         error
	CleanupErr           error `json:"-" yaml:"-"`
	ApiKeyTrackErr       error `json:"-" yaml:"-"`
	ApiKeyAcquireResult  bool  `json:"-" yaml:"-"`
	apiKeyAcquireErr     error
	apiKeyReleaseErr     error
	ApiKeyConcurrency    map[int64]int `json:"-" yaml:"-"`
	ApiKeyConcurrencyErr error         `json:"-" yaml:"-"`

	// 记录调用
	ReleasedAccountIDs       []int64      `json:"-" yaml:"-"`
	ReleasedRequestIDs       []string     `json:"-" yaml:"-"`
	LoadBatchCalls           atomic.Int64 `json:"-" yaml:"-"`
	TrackedAPIKeyIDs         []int64      `json:"-" yaml:"-"`
	TrackedAPIKeyRequestIDs  []string     `json:"-" yaml:"-"`
	ReleasedAPIKeyIDs        []int64      `json:"-" yaml:"-"`
	ReleasedAPIKeyRequestIDs []string     `json:"-" yaml:"-"`
}

func (c *StubConcurrencyCacheForTest) AcquireAccountSlot(_ context.Context, _ int64, _ int, _ string) (bool, error) {
	return c.AcquireResult, c.AcquireErr
}

func (c *StubConcurrencyCacheForTest) ReleaseAccountSlot(_ context.Context, accountID int64, requestID string) error {
	c.ReleasedAccountIDs = append(c.ReleasedAccountIDs, accountID)
	c.ReleasedRequestIDs = append(c.ReleasedRequestIDs, requestID)
	return c.releaseErr
}

func (c *StubConcurrencyCacheForTest) GetAccountConcurrency(_ context.Context, _ int64) (int, error) {
	return c.Concurrency, c.concurrencyErr
}

func (c *StubConcurrencyCacheForTest) GetAccountConcurrencyBatch(_ context.Context, accountIDs []int64) (map[int64]int, error) {
	result := make(map[int64]int, len(accountIDs))
	for _, accountID := range accountIDs {
		if c.concurrencyErr != nil {
			return nil, c.concurrencyErr
		}
		result[accountID] = c.Concurrency
	}
	return result, nil
}

func (c *StubConcurrencyCacheForTest) IncrementAccountWaitCount(_ context.Context, _ int64, _ int) (bool, error) {
	return c.WaitAllowed, c.WaitErr
}

func (c *StubConcurrencyCacheForTest) DecrementAccountWaitCount(_ context.Context, _ int64) error {
	return nil
}

func (c *StubConcurrencyCacheForTest) GetAccountWaitingCount(_ context.Context, _ int64) (int, error) {
	return c.WaitCount, c.waitCountErr
}

func (c *StubConcurrencyCacheForTest) AcquireUserSlot(_ context.Context, _ int64, _ int, _ string) (bool, error) {
	return c.AcquireResult, c.AcquireErr
}

func (c *StubConcurrencyCacheForTest) ReleaseUserSlot(_ context.Context, _ int64, _ string) error {
	return c.releaseErr
}

func (c *StubConcurrencyCacheForTest) GetUserConcurrency(_ context.Context, _ int64) (int, error) {
	return c.Concurrency, c.concurrencyErr
}

func (c *StubConcurrencyCacheForTest) TrackAPIKeySlot(_ context.Context, apiKeyID int64, requestID string) error {
	c.TrackedAPIKeyIDs = append(c.TrackedAPIKeyIDs, apiKeyID)
	c.TrackedAPIKeyRequestIDs = append(c.TrackedAPIKeyRequestIDs, requestID)
	return c.ApiKeyTrackErr
}

func (c *StubConcurrencyCacheForTest) AcquireAPIKeySlot(_ context.Context, apiKeyID int64, _ int, requestID string) (bool, error) {
	c.TrackedAPIKeyIDs = append(c.TrackedAPIKeyIDs, apiKeyID)
	c.TrackedAPIKeyRequestIDs = append(c.TrackedAPIKeyRequestIDs, requestID)
	return c.ApiKeyAcquireResult, c.apiKeyAcquireErr
}

func (c *StubConcurrencyCacheForTest) ReleaseAPIKeySlot(_ context.Context, apiKeyID int64, requestID string) error {
	c.ReleasedAPIKeyIDs = append(c.ReleasedAPIKeyIDs, apiKeyID)
	c.ReleasedAPIKeyRequestIDs = append(c.ReleasedAPIKeyRequestIDs, requestID)
	return c.apiKeyReleaseErr
}

func (c *StubConcurrencyCacheForTest) GetAPIKeyConcurrencyBatch(_ context.Context, apiKeyIDs []int64) (map[int64]int, error) {
	if c.ApiKeyConcurrencyErr != nil {
		return nil, c.ApiKeyConcurrencyErr
	}
	result := make(map[int64]int, len(apiKeyIDs))
	for _, apiKeyID := range apiKeyIDs {
		result[apiKeyID] = c.ApiKeyConcurrency[apiKeyID]
	}
	return result, nil
}

func (c *StubConcurrencyCacheForTest) IncrementWaitCount(_ context.Context, _ int64, _ int) (bool, error) {
	return c.WaitAllowed, c.WaitErr
}

func (c *StubConcurrencyCacheForTest) DecrementWaitCount(_ context.Context, _ int64) error {
	return nil
}

func (c *StubConcurrencyCacheForTest) GetAccountsLoadBatch(_ context.Context, _ []domain.AccountWithConcurrency) (map[int64]*domain.AccountLoadInfo, error) {
	c.LoadBatchCalls.Add(1)
	return c.LoadBatch, c.loadBatchErr
}

func (c *StubConcurrencyCacheForTest) GetUsersLoadBatch(_ context.Context, _ []domain.UserWithConcurrency) (map[int64]*domain.UserLoadInfo, error) {
	return c.usersLoadBatch, c.usersLoadErr
}

func (c *StubConcurrencyCacheForTest) CleanupExpiredAccountSlots(_ context.Context, _ int64) error {
	return c.CleanupErr
}

func (c *StubConcurrencyCacheForTest) CleanupExpiredAccountSlotKeys(_ context.Context) error {
	return c.CleanupErr
}

func (c *StubConcurrencyCacheForTest) CleanupStaleProcessSlots(_ context.Context, _ string) error {
	return c.CleanupErr
}
