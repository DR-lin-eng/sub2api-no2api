//go:build unit

package channelmonitor

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type scopedMonitorRepoStub struct {
	ChannelMonitorRepository
	monitors []*ChannelMonitor
}

func (r *scopedMonitorRepoStub) ListEnabled(context.Context) ([]*ChannelMonitor, error) {
	return r.monitors, nil
}

func (r *scopedMonitorRepoStub) GetByID(_ context.Context, id int64) (*ChannelMonitor, error) {
	for _, m := range r.monitors {
		if m.ID == id {
			return m, nil
		}
	}
	return nil, ErrChannelMonitorNotFound
}

func (r *scopedMonitorRepoStub) ListLatestForMonitorIDs(context.Context, []int64) (map[int64][]*ChannelMonitorLatest, error) {
	return map[int64][]*ChannelMonitorLatest{}, nil
}

func (r *scopedMonitorRepoStub) ComputeAvailabilityForMonitors(context.Context, []int64, int) (map[int64][]*ChannelMonitorAvailability, error) {
	return map[int64][]*ChannelMonitorAvailability{}, nil
}

func (r *scopedMonitorRepoStub) ListRecentHistoryForMonitors(context.Context, []int64, map[int64]string, int) (map[int64][]*ChannelMonitorHistoryEntry, error) {
	return map[int64][]*ChannelMonitorHistoryEntry{}, nil
}

type scopedChannelRepoStub struct {
	ChannelLookup
	groups map[int64][]int64
	calls  int
}

func (r *scopedChannelRepoStub) GetGroupIDs(_ context.Context, channelID int64) ([]int64, error) {
	r.calls++
	return r.groups[channelID], nil
}

func scopedMonitorFixture() ([]*ChannelMonitor, *scopedChannelRepoStub) {
	return []*ChannelMonitor{
			{ID: 1, Name: "active", Enabled: true, MonitorMode: MonitorModeActive, PrimaryModel: "m"},
			{ID: 2, Name: "group-ok", Enabled: true, MonitorMode: MonitorModePassive, GroupID: cmScopeInt64Ptr(10), PrimaryModel: "m"},
			{ID: 3, Name: "group-denied", Enabled: true, MonitorMode: MonitorModePassive, GroupID: cmScopeInt64Ptr(11), PrimaryModel: "m"},
			{ID: 4, Name: "channel-ok", Enabled: true, MonitorMode: MonitorModePassive, ChannelID: cmScopeInt64Ptr(5), PrimaryModel: "m"},
			{ID: 5, Name: "channel-denied", Enabled: true, MonitorMode: MonitorModePassive, ChannelID: cmScopeInt64Ptr(6), PrimaryModel: "m"},
			{ID: 6, Name: "channel-ok-2", Enabled: true, MonitorMode: MonitorModePassive, ChannelID: cmScopeInt64Ptr(5), PrimaryModel: "m"},
		}, &scopedChannelRepoStub{groups: map[int64][]int64{
			5: {11, 10},
			6: {12},
		}}
}

func cmScopeInt64Ptr(v int64) *int64 { return &v }

func TestChannelMonitorScopeResolverFiltersPassiveTargets(t *testing.T) {
	monitors, channelRepo := scopedMonitorFixture()
	svc := NewChannelMonitorService(&scopedMonitorRepoStub{monitors: monitors}, nil, channelRepo)
	resolver := svc.newScopeResolver(NewChannelMonitorViewerScope([]int64{10}))

	var visible []int64
	for _, m := range monitors {
		ok, err := resolver.visible(context.Background(), m)
		require.NoError(t, err)
		if ok {
			visible = append(visible, m.ID)
		}
	}
	require.Equal(t, []int64{1, 2, 4, 6}, visible)
	require.Equal(t, 2, channelRepo.calls, "channel groups are memoized per request")
}

func TestChannelMonitorNilScopeIsUnrestricted(t *testing.T) {
	monitors, channelRepo := scopedMonitorFixture()
	svc := NewChannelMonitorService(&scopedMonitorRepoStub{monitors: monitors}, nil, channelRepo)
	for _, m := range monitors {
		ok, err := svc.newScopeResolver(nil).visible(context.Background(), m)
		require.NoError(t, err)
		require.True(t, ok)
	}
	require.Zero(t, channelRepo.calls)
}

func TestChannelMonitorDetailForViewerHidesOutOfScope(t *testing.T) {
	monitors, channelRepo := scopedMonitorFixture()
	svc := NewChannelMonitorService(&scopedMonitorRepoStub{monitors: monitors}, nil, channelRepo)
	scope := NewChannelMonitorViewerScope([]int64{10})

	_, err := svc.GetUserDetailForViewer(context.Background(), 3, scope)
	require.ErrorIs(t, err, ErrChannelMonitorNotFound)

	details, err := svc.GetUserDetailsForViewer(context.Background(), []int64{2, 3, 5, 99}, scope)
	require.NoError(t, err)
	require.Len(t, details, 1)
	require.Equal(t, int64(2), details[0].ID)
}

func TestChannelMonitorListUserViewForViewerFilters(t *testing.T) {
	monitors, channelRepo := scopedMonitorFixture()
	svc := NewChannelMonitorService(&scopedMonitorRepoStub{monitors: monitors}, nil, channelRepo)
	views, err := svc.ListUserViewForViewer(context.Background(), NewChannelMonitorViewerScope(nil))
	require.NoError(t, err)
	require.Len(t, views, 1)
	require.Equal(t, int64(1), views[0].ID)

	all, err := svc.ListUserViewForViewer(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, all, len(monitors))
}

type viewerPolicyStub struct{ runtime ChannelMonitorViewerRuntime }

func (s viewerPolicyStub) GetChannelMonitorViewerRuntime(context.Context) ChannelMonitorViewerRuntime {
	return s.runtime
}

func TestPassiveMinimumSampleKeepsSmallWindowsUnknown(t *testing.T) {
	now := time.Now()
	sample := &ChannelMonitorPassiveSample{Model: "m", SuccessCount: 0, FailureCount: 2}

	require.Equal(t, MonitorStatusFailed, passiveSampleToCheckResultWithMinimum(sample, now, 1).Status, "default min=1 keeps old behavior")
	small := passiveSampleToCheckResultWithMinimum(sample, now, 5)
	require.Equal(t, MonitorStatusUnknown, small.Status)
	require.Contains(t, small.Message, "below minimum sample 5")

	enough := passiveSampleToCheckResultWithMinimum(&ChannelMonitorPassiveSample{Model: "m", SuccessCount: 5}, now, 5)
	require.Equal(t, MonitorStatusOperational, enough.Status)
}

func TestPassiveCheckReadsMinimumSamplePolicy(t *testing.T) {
	repo := &passiveChannelMonitorRepoStub{
		monitor: &ChannelMonitor{ID: 1, MonitorMode: MonitorModePassive, ChannelID: cmScopeInt64Ptr(7), Provider: "openai", PrimaryModel: "m", IntervalSeconds: 60},
		samples: []*ChannelMonitorPassiveSample{{Model: "m", FailureCount: 1}},
	}
	svc := NewChannelMonitorService(repo, nil)
	svc.SetViewerPolicyReader(viewerPolicyStub{runtime: ChannelMonitorViewerRuntime{PassiveMinSamples: 3}})
	results, err := svc.RunCheck(context.Background(), 1)
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, MonitorStatusUnknown, results[0].Status)
}

func TestParseChannelMonitorPassiveMinSamples(t *testing.T) {
	require.Equal(t, 1, ParseChannelMonitorPassiveMinSamples(""))
	require.Equal(t, 1, ParseChannelMonitorPassiveMinSamples("0"))
	require.Equal(t, 25, ParseChannelMonitorPassiveMinSamples(" 25 "))
	require.Equal(t, 10000, ParseChannelMonitorPassiveMinSamples("99999"))
}

type rankingRepoStub struct {
	rows  []*ChannelMonitorUserRankingRow
	calls atomic.Int32
	limit int
}

func (r *rankingRepoStub) ListPassiveUserRanking(_ context.Context, _, _ *int64, _ string, _ []string, _, _ time.Time, limit int) ([]*ChannelMonitorUserRankingRow, error) {
	r.calls.Add(1)
	r.limit = limit
	return r.rows, nil
}

func newRankingService(t *testing.T, policy ChannelMonitorViewerRuntime) (*ChannelMonitorService, *rankingRepoStub) {
	t.Helper()
	monitors, channelRepo := scopedMonitorFixture()
	svc := NewChannelMonitorService(&scopedMonitorRepoStub{monitors: monitors}, nil, channelRepo)
	svc.SetViewerPolicyReader(viewerPolicyStub{runtime: policy})
	ranking := &rankingRepoStub{rows: []*ChannelMonitorUserRankingRow{
		{UserID: 7, Email: "alice@example.com", Username: "alice", SuccessCount: 9, FailureCount: 1},
		{UserID: 8, Email: "bob@example.com", SuccessCount: 3},
		{UserID: 9, FailureCount: 2},
	}}
	svc.SetUserRankingRepository(ranking)
	return svc, ranking
}

func TestChannelMonitorUserRankingDisabledForUsersByDefault(t *testing.T) {
	svc, repo := newRankingService(t, DefaultChannelMonitorViewerRuntime())
	result, err := svc.GetUserRanking(context.Background(), 2, "", 7, false, nil)
	require.NoError(t, err)
	require.False(t, result.Enabled)
	require.Empty(t, result.Items)
	require.Zero(t, repo.calls.Load())
}

func TestChannelMonitorUserRankingMasksOtherUsersAndCaches(t *testing.T) {
	svc, repo := newRankingService(t, ChannelMonitorViewerRuntime{PassiveMinSamples: 1, UserRankingEnabled: true})
	result, err := svc.GetUserRanking(context.Background(), 2, "24h", 8, false, nil)
	require.NoError(t, err)
	require.True(t, result.Enabled)
	require.Len(t, result.Items, 3)
	require.Equal(t, "a***", result.Items[0].DisplayLabel)
	require.Nil(t, result.Items[0].UserID)
	require.Equal(t, int64(10), result.Items[0].RequestCount)
	require.InDelta(t, 90.0, *result.Items[0].SuccessRate, 0.001)
	require.True(t, result.Items[1].IsSelf)
	require.Equal(t, "bob@example.com", result.Items[1].DisplayLabel)
	require.Equal(t, "***", result.Items[2].DisplayLabel)
	require.Equal(t, channelMonitorRankingLimit, repo.limit)

	_, err = svc.GetUserRanking(context.Background(), 2, "24h", 7, false, nil)
	require.NoError(t, err)
	require.Equal(t, int32(1), repo.calls.Load(), "second viewer reuses the cached rows")
}

func TestChannelMonitorUserRankingAdminSeesIdentity(t *testing.T) {
	svc, _ := newRankingService(t, DefaultChannelMonitorViewerRuntime())
	result, err := svc.GetUserRanking(context.Background(), 2, "1h", 1, true, nil)
	require.NoError(t, err)
	require.True(t, result.Enabled)
	require.Equal(t, "alice", result.Items[0].DisplayLabel)
	require.Equal(t, int64(7), *result.Items[0].UserID)
}

func TestChannelMonitorUserRankingRespectsScopeAndWindow(t *testing.T) {
	svc, _ := newRankingService(t, ChannelMonitorViewerRuntime{PassiveMinSamples: 1, UserRankingEnabled: true})
	_, err := svc.GetUserRanking(context.Background(), 3, "24h", 7, false, NewChannelMonitorViewerScope([]int64{10}))
	require.ErrorIs(t, err, ErrChannelMonitorNotFound)
	_, err = svc.GetUserRanking(context.Background(), 2, "7d", 7, false, nil)
	require.ErrorIs(t, err, ErrChannelMonitorInvalidRankingWindow)

	active, err := svc.GetUserRanking(context.Background(), 1, "24h", 7, false, nil)
	require.NoError(t, err)
	require.True(t, active.Enabled)
	require.Empty(t, active.Items, "active monitors have no passive traffic ranking")
}

func BenchmarkBuildChannelMonitorRankingItems(b *testing.B) {
	rows := make([]*ChannelMonitorUserRankingRow, channelMonitorRankingLimit)
	for i := range rows {
		rows[i] = &ChannelMonitorUserRankingRow{UserID: int64(i + 1), Email: "user@example.com", SuccessCount: 100, FailureCount: 3}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = buildChannelMonitorRankingItems(rows, 5, false)
	}
}
