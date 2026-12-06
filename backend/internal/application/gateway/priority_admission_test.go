//go:build unit

package gateway

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func enablePriorityAdmissionForTest(svc *scheduler.ConcurrencyService, count int, bytes int64) {
	svc.SetPriorityAdmissionRuntimeConfig(scheduler.PriorityAdmissionRuntimeConfig{
		Enabled:                 true,
		PendingLimitPerInstance: count,
		PendingBytesPerInstance: bytes,
	})
}

func TestSchedulerAccountAdmissionUsesCapturedSnapshotAfterGlobalDisable(t *testing.T) {
	for _, tc := range []struct {
		name    string
		acquire func(*scheduler.ConcurrencyService, context.Context) (*scheduler.AcquireResult, error)
	}{
		{
			name: "anthropic gateway",
			acquire: func(concurrency *scheduler.ConcurrencyService, ctx context.Context) (*scheduler.AcquireResult, error) {
				gateway := &GatewayService{concurrencyService: nilcontract.Normalize[GatewayConcurrency](concurrency)}
				return gateway.tryAcquireAccountSlot(ctx, 1, 1)
			},
		},
		{
			name: "openai gateway",
			acquire: func(concurrency *scheduler.ConcurrencyService, ctx context.Context) (*scheduler.AcquireResult, error) {
				gateway := &OpenAIGatewayService{concurrencyService: nilcontract.Normalize[GatewayConcurrency](concurrency)}
				return gateway.TryAcquireAccountSlot(ctx, 1, 1)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := &testutil.PriorityAdmissionCacheForTest{
				PriorityStatuses: []domain.PriorityAccountAdmissionStatus{domain.PriorityAccountAdmissionRejected},
			}
			cache.AcquireResult = true
			concurrency := scheduler.NewConcurrencyService(cache)
			enablePriorityAdmissionForTest(concurrency, 4, 100)
			ctx, enabled := concurrency.WithPriorityAdmissionRequestSnapshot(context.Background(), domain.RequestSchedulingTierNormal)
			require.True(t, enabled)
			concurrency.SetPriorityAdmissionRuntimeConfig(scheduler.DefaultPriorityAdmissionRuntimeConfig())

			result, err := tc.acquire(concurrency, ctx)
			require.NoError(t, err)
			require.False(t, result.Acquired)
			require.Equal(t, 1, cache.PriorityAcquireCalls)
			require.Zero(t, cache.LegacyAcquireCalls)

			result, err = concurrency.AcquireAccountSlot(context.Background(), 2, 1)
			require.NoError(t, err)
			require.True(t, result.Acquired)
			require.Equal(t, 1, cache.PriorityAcquireCalls)
			require.Equal(t, 1, cache.LegacyAcquireCalls)
			result.ReleaseFunc()
		})
	}
}
