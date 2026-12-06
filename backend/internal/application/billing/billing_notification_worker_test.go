package billing

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	appnotification "github.com/DR-lin-eng/sub2api-no2api/internal/application/notification"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

func TestUsageNotificationsBoundWorkAndCancelOnStop(t *testing.T) {
	w := newUsageNotificationWorker()
	t.Cleanup(w.stop)
	started := make(chan context.Context, usageNotificationWorkers)
	var running, queuedRan atomic.Int64
	for range usageNotificationWorkers {
		require.True(t, w.submit(func(ctx context.Context) {
			running.Add(1)
			defer running.Add(-1)
			started <- ctx
			<-ctx.Done()
		}))
	}
	for range usageNotificationWorkers {
		select {
		case ctx := <-started:
			deadline, ok := ctx.Deadline()
			require.True(t, ok)
			require.InDelta(t, usageNotificationTimeout.Seconds(), time.Until(deadline).Seconds(), 2)
		case <-time.After(2 * time.Second):
			t.Fatal("notification worker did not start")
		}
	}
	for range usageNotificationQueueSize {
		require.True(t, w.submit(func(context.Context) { queuedRan.Add(1) }))
	}
	require.False(t, w.submit(func(context.Context) { queuedRan.Add(1) }))
	require.Equal(t, int64(usageNotificationWorkers), running.Load())
	require.Equal(t, uint64(1), w.dropped.Load())

	w.stop()
	w.stop()
	require.Zero(t, running.Load())
	require.Zero(t, queuedRan.Load(), "shutdown must not start queued settings reads or email deliveries")
	require.False(t, w.submit(func(context.Context) { t.Error("stopped worker accepted work") }))
}

type notificationCancellationSettings struct {
	ports.SettingRepository
	started chan context.Context
}

func (s *notificationCancellationSettings) GetMultiple(ctx context.Context, _ []string) (map[string]string, error) {
	s.started <- ctx
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestBalanceNotifyStopCancelsSettingsReads(t *testing.T) {
	settings := &notificationCancellationSettings{started: make(chan context.Context, 1)}
	s := NewBalanceNotifyService(appnotification.NewEmailService(settings, nil), settings, nil)
	t.Cleanup(s.Stop)
	s.SubmitUsageNotifications(&PostUsageBillingParams{
		Cost: &CostBreakdown{ActualCost: 1},
		User: &domain.User{ID: 1, BalanceNotifyEnabled: true},
	}, &BillingDeps{BalanceNotifyService: s}, nil)
	select {
	case ctx := <-settings.started:
		_, ok := ctx.Deadline()
		require.True(t, ok)
	case <-time.After(2 * time.Second):
		t.Fatal("notification settings read did not start")
	}
	s.Stop()
}
