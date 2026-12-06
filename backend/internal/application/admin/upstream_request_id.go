package admin

import (
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"golang.org/x/net/http/httpguts"
)

// ValidateUpstreamRequestIDHeaderExtra normalizes the header name in extra: it
// must be a valid HTTP field name of at most 64 bytes; blank clears it.
func ValidateUpstreamRequestIDHeaderExtra(extra map[string]any) error {
	if extra == nil {
		return nil
	}
	raw, ok := extra[gatewaycore.AccountExtraUpstreamRequestIDHeader]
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
		extra[gatewaycore.AccountExtraUpstreamRequestIDHeader] = ""
		return nil
	}
	if len(name) > gatewaycore.MaxUpstreamRequestIDHeaderNameLen || !httpguts.ValidHeaderFieldName(name) {
		return infraerrors.BadRequest("INVALID_UPSTREAM_REQUEST_ID_HEADER", "upstream_request_id_header must be a valid HTTP header name of at most 64 bytes")
	}
	extra[gatewaycore.AccountExtraUpstreamRequestIDHeader] = name
	return nil
}
