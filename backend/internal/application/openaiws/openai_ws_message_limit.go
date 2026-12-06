package openaiws

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// openAIWSMaxMessageBytesHeader is the WebSocket handshake response header the
// ChatGPT Codex backend uses to announce the largest message it accepts. The
// official Codex client reads the same header to decide when a request is too
// large for WebSocket.
const OpenAIWSMaxMessageBytesHeader = "x-codex-websocket-max-message-bytes"

const (
	// openAIWSUpstreamMessageLimitTTL bounds how long an announced limit is
	// trusted without a fresh handshake from the same account.
	openAIWSUpstreamMessageLimitTTL = 24 * time.Hour
	// openAIWSUpstreamMessageLimitMargin leaves room for fields the gateway adds
	// to a client message before forwarding it upstream.
	OpenAIWSUpstreamMessageLimitMargin int64 = 1024 * 1024
	// openAIWSUpstreamMessageLimitMax rejects implausible header values.
	openAIWSUpstreamMessageLimitMax int64 = 1 << 30
)

// HTTP bridge threshold sources, reported in bridge logs.
const (
	openAIWSBridgeThresholdSourceDefault  = "default"
	OpenAIWSBridgeThresholdSourceConfig   = "config"
	OpenAIWSBridgeThresholdSourceUpstream = "upstream"
)

type openAIWSUpstreamMessageLimit struct {
	bytes      int64
	observedAt time.Time
}

// openAIWSUpstreamMessageLimitRegistry remembers the message limit announced
// by the most recent upstream handshake of each account. The HTTP bridge
// decision is made before an upstream connection is acquired, so it relies on
// limits observed by earlier handshakes.
type openAIWSUpstreamMessageLimitRegistry struct {
	mu          sync.RWMutex
	limits      map[int64]openAIWSUpstreamMessageLimit
	nextCleanup time.Time
}

var OpenAIWSUpstreamMessageLimits = &openAIWSUpstreamMessageLimitRegistry{}

// parseOpenAIWSMaxMessageBytes returns the limit announced in handshake
// response headers, or false when the header is missing or invalid.
func parseOpenAIWSMaxMessageBytes(headers http.Header) (int64, bool) {
	if headers == nil {
		return 0, false
	}
	raw := strings.TrimSpace(headers.Get(OpenAIWSMaxMessageBytesHeader))
	if raw == "" {
		return 0, false
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 || value > openAIWSUpstreamMessageLimitMax {
		return 0, false
	}
	return value, true
}

// record stores the limit announced by a successful handshake. A handshake
// without a valid limit clears the stored value so the account falls back to
// the configured threshold.
func (r *openAIWSUpstreamMessageLimitRegistry) record(accountID int64, headers http.Header, now time.Time) {
	if r == nil || accountID <= 0 {
		return
	}
	limit, ok := parseOpenAIWSMaxMessageBytes(headers)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.limits == nil {
		r.limits = make(map[int64]openAIWSUpstreamMessageLimit)
	}
	if !now.Before(r.nextCleanup) {
		for id, entry := range r.limits {
			if now.Sub(entry.observedAt) > openAIWSUpstreamMessageLimitTTL {
				delete(r.limits, id)
			}
		}
		r.nextCleanup = now.Add(openAIWSUpstreamMessageLimitTTL)
	}
	if !ok {
		delete(r.limits, accountID)
		return
	}
	r.limits[accountID] = openAIWSUpstreamMessageLimit{bytes: limit, observedAt: now}
}

func (r *openAIWSUpstreamMessageLimitRegistry) Lookup(accountID int64, now time.Time) (int64, bool) {
	if r == nil || accountID <= 0 {
		return 0, false
	}
	r.mu.RLock()
	entry, ok := r.limits[accountID]
	r.mu.RUnlock()
	if !ok || now.Sub(entry.observedAt) > openAIWSUpstreamMessageLimitTTL {
		return 0, false
	}
	return entry.bytes, true
}

func RecordOpenAIWSUpstreamMessageLimit(accountID int64, headers http.Header) {
	OpenAIWSUpstreamMessageLimits.record(accountID, headers, time.Now())
}

// SetOpenAIWSClientMaxMessageBytesHeader announces the gateway's client read
// limit in the WebSocket handshake response, so Codex clients stop before
// uploading a message the gateway would reject. It must be called before the
// connection is accepted.
func SetOpenAIWSClientMaxMessageBytesHeader(headers http.Header, readLimit int64) {
	if headers == nil || readLimit <= 0 {
		return
	}
	headers.Set(OpenAIWSMaxMessageBytesHeader, strconv.FormatInt(readLimit, 10))
}
