package adminnotify

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Channel struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type Monitor struct {
	ID                  int64
	Name, Model, Status string
	Channel             string
	// Only used to classify errors, never included in outgoing content or delivery state.
	Failure   string
	CheckedAt time.Time
	Billing   bool
}

// Debt is the most recent upstream billing signal for an account within the window.
type Debt struct {
	AccountID int64
	Channels  string
	Seen      int64
}

type Snapshot struct {
	Channels []Channel
	Monitors []Monitor
	Debts    []Debt
}

type Receipt struct {
	Attempt int64 `json:"attempt"`
	Success bool  `json:"success"`
	RetryAt int64 `json:"retry_at"`
}

// State is per destination. Only advance the baseline after successful delivery.
type State struct {
	Receipt
	Destination string            `json:"destination"`
	SavedAt     int64             `json:"saved_at"`
	ReportSlot  int64             `json:"report_slot"`
	Status      map[string]string `json:"status"`
	LastDebt    map[string]int64  `json:"last_debt"`
	Failures    int               `json:"failures"`
}

type Message struct{ Title, Body string }

func (p Policy) local(zh, en string) string {
	if p.Language == "en" {
		return en
	}
	return zh
}

func (p Policy) TestMessage() Message {
	return Message{"Sub2API · " + p.local("通知测试", "Notification test"), p.local("管理员通知测试成功。", "Administrator notification test succeeded.")}
}

func label(s string) string {
	// Keep remote Markdown, HTML and control characters out of push previews.
	clean := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || strings.ContainsRune(" ._-/·#", r) {
			return r
		}
		return ' '
	}, s)
	clean = strings.Join(strings.Fields(clean), " ")
	if utf8.RuneCountInString(clean) > 48 {
		return string([]rune(clean)[:47]) + "…"
	}
	return clean
}

func (p Policy) reportSlot(now time.Time) time.Time {
	// At 10:00 a failed 09:59 report is still due. Keep its slot until the
	// next scheduled minute, including through midnight and UTC offset changes.
	elapsed := (now.Minute() - p.Minute + 60) % 60
	return now.Truncate(time.Minute).Add(-time.Duration(elapsed) * time.Minute)
}

func (p Policy) Plan(now time.Time, since int64, prev State, snap Snapshot) (State, Message) {
	next := State{Receipt: prev.Receipt, Destination: prev.Destination, ReportSlot: prev.ReportSlot, Status: map[string]string{}, LastDebt: map[string]int64{}}
	// Cooldowns can exceed the one-hour observation window. Do not forget a
	// recently notified account or model just because a sample disappears.
	if p.Balance {
		for key, at := range prev.LastDebt {
			if at+int64(p.Cooldown)*60 > now.Unix() {
				next.LastDebt[key] = at
			}
		}
	}
	slot := p.reportSlot(now)
	report := p.Hourly && slot.Unix() > prev.ReportSlot && slot.Add(time.Minute).Unix() > since
	if report {
		next.ReportSlot = slot.Unix()
	}

	var alerts, problems, details []string
	var active, okCount, degraded, failed, unknown, billingChecks, billingAlerts int
	for _, ch := range snap.Channels {
		key := fmt.Sprintf("c%d", ch.ID)
		state, desc := "inactive", p.local("已停用", "disabled")
		if ch.Active {
			state, desc = "active", p.local("已启用", "enabled")
			active++
		}
		line := fmt.Sprintf("%s #%d %s · %s", p.local("渠道", "Channel"), ch.ID, label(ch.Name), desc)
		next.Status[key] = state
		if old := prev.Status[key]; p.Status && old != "" && old != state && (!ch.Active || p.Recovery) {
			alerts = append(alerts, line)
		} else if report && !ch.Active {
			problems = append(problems, line)
		} else if report {
			details = append(details, line)
		}
	}

	for _, m := range snap.Monitors {
		key := fmt.Sprintf("m%d/%s", m.ID, m.Model)
		old := prev.Status[key]
		state, desc := m.Status, ""
		switch state {
		case "operational":
			okCount++
			desc = p.local("正常", "healthy")
		case "degraded":
			degraded++
			desc = p.local("性能下降", "degraded")
			if !p.Degraded && old == "failed" {
				// Wait for a healthy check before reporting recovery.
				state = old
			}
		case "failed", "error":
			failed++
			state = "failed"
			desc = p.local("异常", "failed")
		default:
			unknown++
			// A quiet passive window or a stale check is not evidence of recovery.
			state = old
			desc = p.local("暂无有效样本", "no recent data")
		}
		next.Status[key] = state
		changed := p.Status && state != old && (state == "failed" || state == "degraded" && p.Degraded)
		if p.Status && p.Recovery && state == "operational" && (old == "failed" || old == "degraded" && p.Degraded) {
			changed = true
			desc = p.local("已恢复", "recovered")
		}
		if p.Balance && m.Billing {
			billingChecks++
			desc = p.local("上游余额不足或需付款", "insufficient balance or payment required")
			changed = next.debtDue(p, prev, key, m.CheckedAt.Unix(), now.Unix()) || changed
			if changed {
				billingAlerts++
			}
		}
		line := fmt.Sprintf("%s #%d %s / %s · %s", p.local("监控", "Monitor"), m.ID, label(m.Name), label(m.Model), desc)
		if m.Channel != "" {
			line = label(m.Channel) + " · " + line
		}
		if changed {
			alerts = append(alerts, line)
		} else if report && (m.Status == "failed" || m.Status == "error" || m.Status == "degraded") {
			problems = append(problems, line)
		} else if report {
			details = append(details, line)
		}
	}
	if p.Balance {
		for _, d := range snap.Debts {
			key := fmt.Sprintf("a%d", d.AccountID)
			scope := label(d.Channels)
			if scope == "" {
				scope = p.local("未关联渠道", "unassigned")
			}
			line := fmt.Sprintf("%s · %s #%d · %s %s", scope, p.local("账号", "Account"), d.AccountID,
				p.local("上游余额不足或需付款", "insufficient balance or payment required"), time.Unix(d.Seen, 0).In(now.Location()).Format("15:04"))
			if next.debtDue(p, prev, key, d.Seen, now.Unix()) {
				billingAlerts++
				alerts = append(alerts, line)
			} else if report {
				problems = append(problems, line)
			}
		}
	}
	if len(alerts) == 0 && !report {
		return next, Message{}
	}

	title := p.local("渠道状态提醒", "Channel alert")
	if report {
		title = p.local("每小时渠道状态报告", "Hourly channel report")
	} else if billingAlerts > 0 {
		title = p.local("渠道欠费提醒", "Upstream billing alert")
	}
	if len(alerts) > 0 {
		title += fmt.Sprintf(" · %d", len(alerts))
	}
	var body strings.Builder
	fmt.Fprint(&body, now.Format("2006-01-02 15:04 MST"))
	if report {
		fmt.Fprintf(&body, p.local("\n渠道启用 %d/%d\n模型监控 正常 %d · 降级 %d · 异常 %d · 未知 %d",
			"\nChannels enabled %d/%d\nModel checks OK %d · degraded %d · failed %d · unknown %d"),
			active, len(snap.Channels), okCount, degraded, failed, unknown)
		if p.Balance {
			fmt.Fprintf(&body, p.local("\n近一小时欠费账号 %d · 当前欠费监控 %d", "\nAccounts with billing signals in the past hour %d · current monitor billing errors %d"), len(snap.Debts), billingChecks)
		}
	}
	lines := append(append(alerts, problems...), details...)
	for i, line := range lines {
		if body.Len()+len(line) > 2700 {
			fmt.Fprintf(&body, p.local("\n另有 %d 项，请查看管理端。", "\n%d more. See the admin console."), len(lines)-i)
			break
		}
		fmt.Fprint(&body, "\n", line)
	}
	return next, Message{"Sub2API · " + title, body.String()}
}

// A new observation is required after the cooldown. Re-reading a cached error cannot rearm it.
func (next *State) debtDue(p Policy, prev State, key string, observed, now int64) bool {
	last := prev.LastDebt[key]
	if last == 0 || observed >= last+int64(p.Cooldown)*60 {
		next.LastDebt[key] = now
		return true
	}
	next.LastDebt[key] = last
	return false
}
