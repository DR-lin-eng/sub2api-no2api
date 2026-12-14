package adminnotify

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestHourlyScheduleClockAndCatchUp(t *testing.T) {
	cfg := DefaultPolicy()
	cfg.Enabled = true
	cfg.Minute = 15
	now := time.Date(2026, 12, 14, 8, 14, 30, 0, time.FixedZone("SGT", 8*3600))
	since := now.Unix()
	snap := Snapshot{
		Channels: []Channel{{ID: 1, Name: "Production", Active: true}, {ID: 2, Name: "Backup"}},
		Monitors: []Monitor{{ID: 9, Model: "alpha", Status: "operational"}, {ID: 9, Model: "beta", Status: "unknown"}},
	}
	prev, msg := cfg.Plan(now, since, State{}, snap)
	require.Empty(t, msg)
	due := now.Add(time.Minute)
	sent, msg := cfg.Plan(due, since, prev, snap)
	require.Contains(t, msg.Title, "每小时")
	require.Contains(t, msg.Body, "渠道启用 1/2")
	require.Contains(t, msg.Body, "08:15 SGT")
	require.Contains(t, msg.Body, "未知 1")
	require.Contains(t, msg.Body, "Production")
	require.Contains(t, msg.Body, "beta")
	for _, d := range []time.Duration{0, 20 * time.Second, 45 * time.Minute, 59 * time.Minute} {
		_, msg = cfg.Plan(due.Add(d), since, sent, snap)
		require.Empty(t, msg)
	}
	_, msg = cfg.Plan(due.Add(time.Hour), since, sent, snap)
	require.Contains(t, msg.Body, "09:15")
	// Restart after the specified minute catches up only the current hour.
	_, msg = cfg.Plan(due.Add(29*time.Minute), since, prev, snap)
	require.Contains(t, msg.Title, "每小时")
	cfg.Hourly = false
	_, msg = cfg.Plan(due.Add(time.Hour), since, sent, snap)
	require.Empty(t, msg)
}

func TestAlertStateTransitionsAndUnknownGaps(t *testing.T) {
	cfg := DefaultPolicy()
	cfg.Hourly = false
	snap := Snapshot{Channels: []Channel{{ID: 1, Active: true}}, Monitors: []Monitor{{ID: 4, Name: "My Monitor", Model: "m", Status: "operational"}}}
	var prev State
	advance := func(status string) Message {
		snap.Monitors[0].Status = status
		next, msg := cfg.Plan(time.Now(), 0, prev, snap)
		prev = next
		return msg
	}
	require.Empty(t, advance("operational"))
	require.Contains(t, advance("failed").Body, "异常")
	require.Empty(t, advance("error"))
	require.Empty(t, advance("unknown"))
	require.Empty(t, advance("degraded"))
	require.Contains(t, advance("operational").Body, "已恢复")
	require.Empty(t, advance("operational"))
	cfg.Degraded = true
	require.Contains(t, advance("degraded").Body, "性能下降")
	cfg.Recovery = false
	require.Empty(t, advance("operational"))
	snap.Channels[0].Active = false
	require.Contains(t, advance("operational").Body, "已停用")
	cfg.Recovery = true
	snap.Channels[0].Active = true
	require.Contains(t, advance("operational").Body, "已启用")
}

func TestHourlyReportRetriedAcrossMidnightAndShowsProblemsFirst(t *testing.T) {
	cfg := DefaultPolicy()
	cfg.Status = false
	cfg.Minute = 59
	now := time.Date(2026, 12, 15, 0, 1, 0, 0, time.UTC)
	snap := Snapshot{Monitors: []Monitor{{ID: 5, Name: "important", Status: "failed"}}}
	for i := 1; i <= 120; i++ {
		snap.Channels = append(snap.Channels, Channel{ID: int64(i), Name: strings.Repeat("a", 40), Active: true})
	}
	state, msg := cfg.Plan(now, now.Add(-5*time.Minute).Unix(), State{}, snap)
	require.Contains(t, msg.Body, "important")
	require.Equal(t, now.Add(-2*time.Minute).Unix(), state.ReportSlot)
	_, msg = cfg.Plan(now.Add(time.Minute), 0, state, snap)
	require.Empty(t, msg)
}

func TestDebtRequiresNewSignalAndRespectsLongCooldown(t *testing.T) {
	cfg := DefaultPolicy()
	cfg.Status = false
	cfg.Hourly = false
	cfg.Cooldown = 120
	now := time.Now()
	snap := Snapshot{Debts: []Debt{{AccountID: 23, Channels: "Main", Seen: now.Unix()}}}
	first, msg := cfg.Plan(now, 0, State{}, snap)
	require.Contains(t, msg.Title, "欠费")
	require.Contains(t, msg.Body, "Main · 账号 #23")
	recent, msg := cfg.Plan(now.Add(30*time.Minute), 0, first, snap)
	require.Empty(t, msg)
	gap, msg := cfg.Plan(now.Add(70*time.Minute), 0, recent, Snapshot{})
	require.Empty(t, msg)
	snap.Debts[0].Seen = now.Add(80 * time.Minute).Unix()
	repeat, msg := cfg.Plan(now.Add(80*time.Minute), 0, gap, snap)
	require.Empty(t, msg)
	_, msg = cfg.Plan(now.Add(2*time.Hour), 0, repeat, snap)
	require.Empty(t, msg)
	snap.Debts[0].Seen = now.Add(2 * time.Hour).Unix()
	_, msg = cfg.Plan(now.Add(2*time.Hour), 0, repeat, snap)
	require.Contains(t, msg.Body, "余额不足")
	cfg.Balance = false
	_, msg = cfg.Plan(now, 0, State{}, snap)
	require.Empty(t, msg)
}

func TestDigestBoundedAndNoRawErrors(t *testing.T) {
	cfg := DefaultPolicy()
	cfg.Language = "en"
	snap := Snapshot{}
	for i := 1; i <= 150; i++ {
		snap.Monitors = append(snap.Monitors, Monitor{ID: int64(i), Name: "<a>\n" + strings.Repeat("机", 80), Status: "failed", Failure: "private-error"})
	}
	_, msg := cfg.Plan(time.Now(), 0, State{}, snap)
	require.True(t, utf8.ValidString(msg.Body))
	require.Less(t, len(msg.Body), 3000)
	require.NotContains(t, msg.Body, "<a>")
	require.NotContains(t, msg.Body, "private-error")
	require.Contains(t, msg.Body, "more")
	require.Contains(t, msg.Body, "failed 150")
}

func TestDestinationValidation(t *testing.T) {
	require.True(t, Email.Accepts("ops@example.test"))
	require.False(t, Email.Accepts("ops@example.test\r\ncc:other@example.test"))
	require.False(t, Bark.Accepts("https://api.day.app/device"))
	require.False(t, PushPlus.Accepts("x?key=123"))
	require.False(t, ServerChan.Accepts("sctp12tkey/other"))
	require.Empty(t, ServerChanURL("scx--bad"))
	require.Equal(t, "https://sctapi.ftqq.com/SCT123TEST.send", ServerChanURL("SCT123TEST"))
	require.Equal(t, "https://123.push.ft07.com/send/sctp123tTEST.send", ServerChanURL("sctp123tTEST"))
	require.Equal(t, "https://111.max.ft07.com/scx-111-TestKey.send", ServerChanURL("scx-111-TestKey"))
}
