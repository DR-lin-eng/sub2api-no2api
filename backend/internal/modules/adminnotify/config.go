// Package adminnotify defines the administrator channel alert policy and delivery state.
package adminnotify

import (
	"net/mail"
	"regexp"
	"strings"
)

type Provider string

const (
	Email      Provider = "email"
	Bark       Provider = "bark"
	ServerChan Provider = "serverchan"
	PushPlus   Provider = "pushplus"
)

func Providers() []Provider { return []Provider{Email, Bark, ServerChan, PushPlus} }

type Policy struct {
	Enabled    bool    `json:"enabled"`
	ChannelIDs []int64 `json:"channel_ids"`
	Status     bool    `json:"status_enabled"`
	Degraded   bool    `json:"degraded_enabled"`
	Recovery   bool    `json:"recovery_enabled"`
	Balance    bool    `json:"balance_enabled"`
	Cooldown   int     `json:"cooldown_minutes"`
	Hourly     bool    `json:"hourly_enabled"`
	Minute     int     `json:"report_minute"`
	Language   string  `json:"language"`
}

func DefaultPolicy() Policy {
	return Policy{ChannelIDs: []int64{}, Status: true, Recovery: true, Balance: true, Cooldown: 60, Hourly: true, Language: "zh"}
}

func (p Policy) Valid() bool {
	if p.Minute < 0 || p.Minute > 59 || p.Cooldown < 1 || p.Cooldown > 1440 ||
		(p.Language != "zh" && p.Language != "en") || len(p.ChannelIDs) > 500 ||
		(p.Enabled && !p.Status && !p.Balance && !p.Hourly) {
		return false
	}
	seen := make(map[int64]bool)
	for _, id := range p.ChannelIDs {
		if id < 1 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

var (
	pushKey = regexp.MustCompile(`^[A-Za-z0-9_-]{6,256}$`)
	turbo   = regexp.MustCompile(`^SCT[A-Za-z0-9_-]+$`)
	sc3     = regexp.MustCompile(`^sctp([0-9]{1,20})t[A-Za-z0-9_-]+$`)
	scMax   = regexp.MustCompile(`^scx-([1-9][0-9]{0,19})-[A-Za-z0-9_-]+$`)
)

// ServerChanURL accepts only SendKeys. No user-controlled origin, path separator or query.
func ServerChanURL(key string) string {
	if !pushKey.MatchString(key) {
		return ""
	}
	if turbo.MatchString(key) {
		return "https://sctapi.ftqq.com/" + key + ".send"
	}
	if m := sc3.FindStringSubmatch(key); m != nil {
		return "https://" + m[1] + ".push.ft07.com/send/" + key + ".send"
	}
	if m := scMax.FindStringSubmatch(key); m != nil {
		return "https://" + m[1] + ".max.ft07.com/" + key + ".send"
	}
	return ""
}

func (p Provider) Accepts(value string) bool {
	switch p {
	case Email:
		addr, err := mail.ParseAddress(value)
		return len(value) <= 254 && err == nil && addr.Address == value && !strings.ContainsAny(value, "\r\n")
	case Bark, PushPlus:
		return pushKey.MatchString(value)
	case ServerChan:
		return ServerChanURL(value) != ""
	}
	return false
}
