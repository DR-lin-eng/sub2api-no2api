// Package rasp checks sensitive operations immediately before they execute.
// A nil Guard is the disabled policy. The server installs one policy at startup,
// before building its database and network pools.
package rasp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
)

type Mode string

const (
	Off   Mode = "off"
	Audit Mode = "audit"
	Block Mode = "block"
)

func ParseMode(raw string) (Mode, error) {
	switch mode := Mode(strings.ToLower(strings.TrimSpace(raw))); mode {
	case "":
		return Audit, nil
	case Off, Audit, Block:
		return mode, nil
	default:
		return "", errors.New("security.rasp.mode must be off, audit or block")
	}
}

var (
	// Return a constant error, never the SQL, URL, path or command.
	ErrBlocked = errors.New("operation denied by runtime security policy")
	current    atomic.Pointer[Guard]
)

type rule uint8

const (
	noMatch rule = iota
	sqlMultiple
	sqlPrivileged
	sqlFunction
	networkMetadata
	networkNonPublic
	networkURL
	fileBoundary
	fileType
	archiveEntry
	processCommand
)

var ruleNames = [...]string{
	sqlMultiple:      "sql.multiple_statements",
	sqlPrivileged:    "sql.privileged_operation",
	sqlFunction:      "sql.sensitive_function",
	networkMetadata:  "network.metadata",
	networkNonPublic: "network.non_public",
	networkURL:       "network.invalid_url",
	fileBoundary:     "file.outside_root",
	fileType:         "file.non_regular",
	archiveEntry:     "file.archive_entry",
	processCommand:   "process.unexpected_command",
}

type ruleCounters struct {
	hits atomic.Uint64
	last atomic.Int64
}

type Guard struct {
	mode         Mode
	allowPrivate bool
	rules        [len(ruleNames)]ruleCounters
}

func New(mode Mode, allowPrivate bool) *Guard {
	if mode == Off {
		return nil
	}
	if mode == "" {
		mode = Audit
	}
	return &Guard{mode: mode, allowPrivate: allowPrivate}
}

// Install is for process startup. Existing pools retain their original guard.
func Install(g *Guard) { current.Store(g) }

func Current() *Guard { return current.Load() }

type RuleStats struct {
	Rule     string `json:"rule"`
	Hits     uint64 `json:"hits"`
	LastUnix int64  `json:"last_unix,omitempty"`
}

type Snapshot struct {
	Mode  Mode        `json:"mode"`
	Rules []RuleStats `json:"rules"`
}

// Snapshot exposes process-local counters only. No event data is retained.
func (g *Guard) Snapshot() Snapshot {
	s := Snapshot{Mode: Off, Rules: make([]RuleStats, 0, len(ruleNames)-1)}
	if g == nil {
		return s
	}
	s.Mode = g.mode
	for i := 1; i < len(ruleNames); i++ {
		s.Rules = append(s.Rules, RuleStats{
			Rule: ruleNames[i], Hits: g.rules[i].hits.Load(), LastUnix: g.rules[i].last.Load(),
		})
	}
	return s
}

// Count every match, even when log output is throttled. Maintain no per-client
// state. Event labels are fixed by the call sites, never copied from input.
func (g *Guard) match(ctx context.Context, r rule, operation string) error {
	count := &g.rules[r]
	hits := count.hits.Add(1)
	now := time.Now().Unix()
	if last := count.last.Load(); last < now && count.last.CompareAndSwap(last, now) {
		action := "observe"
		if g.mode == Block {
			action = "block"
		}
		slog.Warn("rasp_event", "component", "rasp", "mode", string(g.mode), "action", action,
			"rule", ruleNames[r], "operation", operation, "hits", hits, "request_ref", requestRef(ctx))
	}
	if g.mode == Block {
		return ErrBlocked
	}
	return nil
}

func requestRef(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	// The correlation header may be client supplied. Never echo it verbatim.
	id, _ := ctx.Value(ctxkey.RequestID).(string)
	if id == "" || len(id) > 128 {
		return ""
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}
