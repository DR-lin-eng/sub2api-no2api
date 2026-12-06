package subscription

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type dailyMidnightResetRepo struct {
	testutil.UserSubRepoNoop
	resetCalled    bool
	newWindowStart time.Time
}

func (r *dailyMidnightResetRepo) ResetDailyUsage(_ context.Context, _ int64, _ *time.Time, newWindowStart time.Time) error {
	r.resetCalled = true
	r.newWindowStart = newWindowStart
	return nil
}

func midnightTestBase() time.Time {
	return timezone.StartOfDay(time.Date(2026, 8, 6, 12, 0, 0, 0, timezone.Location()))
}

func newMidnightTestSubscription(dailyWindowStart, base time.Time) *domain.UserSubscription {
	start := dailyWindowStart
	return &domain.UserSubscription{
		ID:               1,
		UserID:           10,
		GroupID:          20,
		StartsAt:         base.AddDate(0, 0, -3),
		ExpiresAt:        base.AddDate(0, 0, 30),
		DailyUsageUSD:    43.34,
		DailyWindowStart: &start,
	}
}

func TestCheckAndResetWindows_DailyUsesCalendarMidnight(t *testing.T) {
	base := midnightTestBase()
	manualResetAt := base.Add(16*time.Hour + 49*time.Minute)
	now := base.AddDate(0, 0, 1).Add(5 * time.Minute)
	repo := &dailyMidnightResetRepo{}
	svc := NewSubscriptionService(testutil.GroupRepoNoop{}, repo, nil, nil, nil)
	svc.now = func() time.Time { return now }
	sub := newMidnightTestSubscription(manualResetAt, base)

	require.NoError(t, svc.CheckAndResetWindows(context.Background(), sub))
	require.True(t, repo.resetCalled)
	require.Equal(t, base.AddDate(0, 0, 1), repo.newWindowStart)
	require.Zero(t, sub.DailyUsageUSD)
}

func TestCheckAndResetWindows_DailyDoesNotResetWithinCalendarDay(t *testing.T) {
	base := midnightTestBase()
	repo := &dailyMidnightResetRepo{}
	svc := NewSubscriptionService(testutil.GroupRepoNoop{}, repo, nil, nil, nil)
	svc.now = func() time.Time { return base.Add(23*time.Hour + 59*time.Minute) }
	sub := newMidnightTestSubscription(base.Add(16*time.Hour+49*time.Minute), base)

	require.NoError(t, svc.CheckAndResetWindows(context.Background(), sub))
	require.False(t, repo.resetCalled)
	require.Equal(t, 43.34, sub.DailyUsageUSD)
}

func TestDailyResetTime_UsesNextCalendarMidnight(t *testing.T) {
	base := midnightTestBase()
	sub := newMidnightTestSubscription(base.Add(16*time.Hour+49*time.Minute), base)

	resetAt := sub.DailyResetTime()
	require.NotNil(t, resetAt)
	require.Equal(t, base.AddDate(0, 0, 1), *resetAt)
}

func TestNormalizeExpiredWindows_DailyUsageClearsAfterMidnight(t *testing.T) {
	base := midnightTestBase()
	subs := []domain.UserSubscription{*newMidnightTestSubscription(base.Add(16*time.Hour+49*time.Minute), base)}

	normalizeExpiredWindowsAt(subs, base.AddDate(0, 0, 1).Add(time.Minute))

	require.Zero(t, subs[0].DailyUsageUSD)
	require.Nil(t, subs[0].DailyWindowStart)
}

func TestCheckAndResetWindows_OneTimeDailyCardRemainsExempt(t *testing.T) {
	base := midnightTestBase()
	startsAt := base.Add(17 * time.Hour)
	anchor := base
	repo := &dailyMidnightResetRepo{}
	svc := NewSubscriptionService(testutil.GroupRepoNoop{}, repo, nil, nil, nil)
	svc.now = func() time.Time { return base.AddDate(0, 0, 1).Add(2 * time.Hour) }
	sub := &domain.UserSubscription{
		ID: 1, UserID: 10, GroupID: 20,
		StartsAt: startsAt, ExpiresAt: startsAt.AddDate(0, 0, 1),
		DailyUsageUSD: 10, DailyWindowStart: &anchor,
	}

	require.NoError(t, svc.CheckAndResetWindows(context.Background(), sub))
	require.False(t, repo.resetCalled)
	require.Equal(t, 10.0, sub.DailyUsageUSD)
}
