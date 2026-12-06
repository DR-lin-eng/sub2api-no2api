package gateway

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// AccountExtraUpstreamRequestIDHeader names the direct upstream response header
// that carries its request identifier. Unset means nothing is recorded.
const AccountExtraUpstreamRequestIDHeader = "upstream_request_id_header"

const (
	MaxUpstreamRequestIDHeaderNameLen = 64
	// maxUsageUpstreamRequestIDLen matches usage_logs.upstream_request_id VARCHAR(128).
	maxUsageUpstreamRequestIDLen = 128
)

// UpstreamRequestIDHeaderName returns the configured header name, or "".
func UpstreamRequestIDHeaderName(account *domain.Account) string {
	if account == nil {
		return ""
	}
	return strings.TrimSpace(account.GetExtraString(AccountExtraUpstreamRequestIDHeader))
}

// usageUpstreamRequestIDPtr is diagnostic metadata only: it never replaces the
// local request_id or idempotency key. WS turns have no per-turn HTTP headers.
func UsageUpstreamRequestIDPtr(account *domain.Account, h http.Header, wsMode bool) *string {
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
