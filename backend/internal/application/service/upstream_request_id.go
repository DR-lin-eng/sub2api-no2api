package service

import (
	"net/http"
	"strings"
	"unicode/utf8"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"golang.org/x/net/http/httpguts"
)

// AccountExtraUpstreamRequestIDHeader names the direct upstream response header
// that carries its request identifier. Unset means nothing is recorded.
const AccountExtraUpstreamRequestIDHeader = "upstream_request_id_header"

const (
	maxUpstreamRequestIDHeaderNameLen = 64
	// maxUsageUpstreamRequestIDLen matches usage_logs.upstream_request_id VARCHAR(128).
	maxUsageUpstreamRequestIDLen = 128
)

// UpstreamRequestIDHeaderName returns the configured header name, or "".
func UpstreamRequestIDHeaderName(account *Account) string {
	if account == nil {
		return ""
	}
	return strings.TrimSpace(account.GetExtraString(AccountExtraUpstreamRequestIDHeader))
}

// usageUpstreamRequestIDPtr is diagnostic metadata only: it never replaces the
// local request_id or idempotency key. WS turns have no per-turn HTTP headers.
func usageUpstreamRequestIDPtr(account *Account, h http.Header, wsMode bool) *string {
	if wsMode || len(h) == 0 {
		return nil
	}
	name := UpstreamRequestIDHeaderName(account)
	if name == "" {
		return nil
	}
	id := strings.TrimSpace(strings.ToValidUTF8(h.Get(name), ""))
	if len(id) > maxUsageUpstreamRequestIDLen {
		id = id[:maxUsageUpstreamRequestIDLen]
		for len(id) > 0 && !utf8.ValidString(id) {
			id = id[:len(id)-1]
		}
	}
	if id == "" {
		return nil
	}
	return &id
}

// ValidateUpstreamRequestIDHeaderExtra normalizes the header name in extra: it
// must be a valid HTTP field name of at most 64 bytes; blank clears it.
func ValidateUpstreamRequestIDHeaderExtra(extra map[string]any) error {
	if extra == nil {
		return nil
	}
	raw, ok := extra[AccountExtraUpstreamRequestIDHeader]
	if !ok || raw == nil {
		return nil
	}
	name, ok := raw.(string)
	if !ok {
		return infraerrors.BadRequest("INVALID_UPSTREAM_REQUEST_ID_HEADER", "upstream_request_id_header must be a string")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		// Keep the blank key: patch paths merge keys, so deleting would keep the old value.
		extra[AccountExtraUpstreamRequestIDHeader] = ""
		return nil
	}
	if len(name) > maxUpstreamRequestIDHeaderNameLen || !httpguts.ValidHeaderFieldName(name) {
		return infraerrors.BadRequest("INVALID_UPSTREAM_REQUEST_ID_HEADER", "upstream_request_id_header must be a valid HTTP header name of at most 64 bytes")
	}
	extra[AccountExtraUpstreamRequestIDHeader] = name
	return nil
}
