package service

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
const openAIWSMaxMessageBytesHeader = "x-codex-websocket-max-message-bytes"

const (
	// openAIWSUpstreamMessageLimitTTL bounds how long an announced limit is
	// trusted without a fresh handshake from the same account.
	openAIWSUpstreamMessageLimitTTL = 24 * time.Hour
	// openAIWSUpstreamMessageLimitMargin leaves room for fields the gateway adds
	// to a client message before forwarding it upstream.
	openAIWSUpstreamMessageLimitMargin int64 = 1024 * 1024
	// openAIWSUpstreamMessageLimitMax rejects implausible header values.
	openAIWSUpstreamMessageLimitMax int64 = 1 << 30
)

// HTTP bridge threshold sources, reported in bridge logs.
const (
	openAIWSBridgeThresholdSourceDefault  = "default"
	openAIWSBridgeThresholdSourceConfig   = "config"
	openAIWSBridgeThresholdSourceUpstream = "upstream"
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

var openAIWSUpstreamMessageLimits = &openAIWSUpstreamMessageLimitRegistry{}

// parseOpenAIWSMaxMessageBytes returns the limit announced in handshake
// response headers, or false when the header is missing or invalid.
func parseOpenAIWSMaxMessageBytes(headers http.Header) (int64, bool) {
	if headers == nil {
		return 0, false
	}
	raw := strings.TrimSpace(headers.Get(openAIWSMaxMessageBytesHeader))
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

func (r *openAIWSUpstreamMessageLimitRegistry) lookup(accountID int64, now time.Time) (int64, bool) {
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

func recordOpenAIWSUpstreamMessageLimit(accountID int64, headers http.Header) {
	openAIWSUpstreamMessageLimits.record(accountID, headers, time.Now())
}

// openAIWSHTTPBridgeThreshold returns the first-message size from which an
// account's WebSocket session is bridged to HTTP, and where the value came
// from. The node-local budget applies unless a recent upstream handshake
// announced a smaller limit, in which case the threshold drops just below it.
func (s *OpenAIGatewayService) openAIWSHTTPBridgeThreshold(account *Account) (int64, string) {
	local := s.openAIWSHTTPBridgeLocalThresholdBytesForAccount(account)
	if account != nil {
		if limit, ok := openAIWSUpstreamMessageLimits.lookup(account.ID, time.Now()); ok {
			upstream := limit - openAIWSUpstreamMessageLimitMargin
			if upstream <= 0 {
				upstream = limit
			}
			if local <= 0 || upstream < local {
				return upstream, openAIWSBridgeThresholdSourceUpstream
			}
		}
	}
	return local, openAIWSBridgeThresholdSourceConfig
}

// SetOpenAIWSClientMaxMessageBytesHeader announces the gateway's client read
// limit in the WebSocket handshake response, so Codex clients stop before
// uploading a message the gateway would reject. It must be called before the
// connection is accepted.
func SetOpenAIWSClientMaxMessageBytesHeader(headers http.Header, readLimit int64) {
	if headers == nil || readLimit <= 0 {
		return
	}
	headers.Set(openAIWSMaxMessageBytesHeader, strconv.FormatInt(readLimit, 10))
}
