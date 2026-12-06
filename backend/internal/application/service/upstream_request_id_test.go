//go:build unit

package service

import (
	"net/http"
	"strings"
	"testing"

	appadmin "github.com/DR-lin-eng/sub2api-no2api/internal/application/admin"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/stretchr/testify/require"
)

func TestUsageUpstreamRequestIDPtr(t *testing.T) {
	account := &Account{Extra: map[string]any{AccountExtraUpstreamRequestIDHeader: "X-Relay-Request-Id"}}
	h := http.Header{}
	h.Set("X-Relay-Request-Id", " relay-1 ")
	h.Set("X-Request-Id", "default")

	got := gatewaycore.UsageUpstreamRequestIDPtr(account, h, false)
	require.NotNil(t, got)
	require.Equal(t, "relay-1", *got)
	require.Nil(t, gatewaycore.UsageUpstreamRequestIDPtr(account, h, true))
	require.Nil(t, gatewaycore.UsageUpstreamRequestIDPtr(&Account{}, h, false))
	require.Nil(t, gatewaycore.UsageUpstreamRequestIDPtr(nil, h, false))

	h.Set("X-Relay-Request-Id", strings.Repeat("a", 127)+"é")
	got = gatewaycore.UsageUpstreamRequestIDPtr(account, h, false)
	require.NotNil(t, got)
	require.Len(t, *got, 127)
}

func TestValidateUpstreamRequestIDHeaderExtra(t *testing.T) {
	extra := map[string]any{AccountExtraUpstreamRequestIDHeader: "  X-Trace  "}
	require.NoError(t, appadmin.ValidateUpstreamRequestIDHeaderExtra(extra))
	require.Equal(t, "X-Trace", extra[AccountExtraUpstreamRequestIDHeader])

	extra = map[string]any{AccountExtraUpstreamRequestIDHeader: "  "}
	require.NoError(t, appadmin.ValidateUpstreamRequestIDHeaderExtra(extra))
	require.Equal(t, "", extra[AccountExtraUpstreamRequestIDHeader])

	require.Error(t, appadmin.ValidateUpstreamRequestIDHeaderExtra(map[string]any{AccountExtraUpstreamRequestIDHeader: "bad header"}))
	require.Error(t, appadmin.ValidateUpstreamRequestIDHeaderExtra(map[string]any{AccountExtraUpstreamRequestIDHeader: 1}))
	require.Error(t, appadmin.ValidateUpstreamRequestIDHeaderExtra(map[string]any{AccountExtraUpstreamRequestIDHeader: strings.Repeat("a", 65)}))
	require.NoError(t, appadmin.ValidateUpstreamRequestIDHeaderExtra(nil))
}

func TestUsageUpstreamRequestIDPtrDropsInvalidUTF8(t *testing.T) {
	account := &Account{Extra: map[string]any{AccountExtraUpstreamRequestIDHeader: "X-Relay-Id"}}
	h := http.Header{}
	h.Set("X-Relay-Id", "ab\xffcd")
	got := gatewaycore.UsageUpstreamRequestIDPtr(account, h, false)
	require.NotNil(t, got)
	require.Equal(t, "abcd", *got)
	h.Set("X-Relay-Id", "\xff\xfe")
	require.Nil(t, gatewaycore.UsageUpstreamRequestIDPtr(account, h, false))
}
