//go:build unit

package openaiws

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestParseOpenAIWSMaxMessageBytes(t *testing.T) {
	tests := []struct {
		name    string
		headers http.Header
		want    int64
		ok      bool
	}{
		{name: "nil headers"},
		{name: "missing", headers: http.Header{}},
		{name: "valid", headers: openAIWSLimitHeader("134217728"), want: 134217728, ok: true},
		{name: "surrounding spaces", headers: openAIWSLimitHeader(" 1048576 "), want: 1048576, ok: true},
		{name: "zero", headers: openAIWSLimitHeader("0")},
		{name: "negative", headers: openAIWSLimitHeader("-1")},
		{name: "not a number", headers: openAIWSLimitHeader("128MiB")},
		{name: "implausibly large", headers: openAIWSLimitHeader(strconv.FormatInt(openAIWSUpstreamMessageLimitMax+1, 10))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseOpenAIWSMaxMessageBytes(tt.headers)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestOpenAIWSUpstreamMessageLimitRegistry(t *testing.T) {
	registry := &openAIWSUpstreamMessageLimitRegistry{}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	registry.record(1, openAIWSLimitHeader("134217728"), now)
	registry.record(2, openAIWSLimitHeader("16777216"), now)

	limit, ok := registry.Lookup(1, now.Add(time.Hour))
	require.True(t, ok)
	require.Equal(t, int64(134217728), limit)
	limit, ok = registry.Lookup(2, now)
	require.True(t, ok)
	require.Equal(t, int64(16777216), limit)

	_, ok = registry.Lookup(3, now)
	require.False(t, ok, "accounts without a handshake have no limit")
	_, ok = registry.Lookup(1, now.Add(openAIWSUpstreamMessageLimitTTL+time.Second))
	require.False(t, ok, "expired limits are ignored")

	registry.record(1, http.Header{}, now)
	_, ok = registry.Lookup(1, now)
	require.False(t, ok, "a handshake without the header clears the stored limit")

	registry.record(0, openAIWSLimitHeader("1048576"), now)
	_, ok = registry.Lookup(0, now)
	require.False(t, ok, "invalid account IDs are not stored")

	for _, accountID := range []int64{4, 5, 6} {
		registry.record(accountID, openAIWSLimitHeader("1048576"), now)
	}
	require.Len(t, registry.limits, 4, "each current account retains its latest limit")
	registry.record(7, openAIWSLimitHeader("1048576"), now.Add(openAIWSUpstreamMessageLimitTTL+time.Second))
	require.Len(t, registry.limits, 1, "cleanup keeps the currently observed limit")
}

type openAIWSLimitHeaderDialer struct {
	headers http.Header
}

func (d *openAIWSLimitHeaderDialer) Dial(context.Context, string, http.Header, string) (OpenAIWSClientConn, int, http.Header, error) {
	return &openAIWSFakeConn{}, http.StatusSwitchingProtocols, CloneHeader(d.headers), nil
}

func TestOpenAIWSConnPoolDialRecordsUpstreamMessageLimit(t *testing.T) {
	pool := NewOpenAIWSConnPool(&config.Config{})
	pool.SetClientDialerForTest(&openAIWSLimitHeaderDialer{headers: openAIWSLimitHeader("134217728")})
	account := &domain.Account{ID: 940001, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	t.Cleanup(func() { RecordOpenAIWSUpstreamMessageLimit(account.ID, nil) })

	conn, err := pool.DialConn(context.Background(), OpenAIWSAcquireRequest{Account: account, WSURL: "wss://example.test/responses"})
	require.NoError(t, err)
	t.Cleanup(conn.close)

	limit, ok := OpenAIWSUpstreamMessageLimits.Lookup(account.ID, time.Now())
	require.True(t, ok)
	require.Equal(t, int64(134217728), limit)
}

func TestSetOpenAIWSClientMaxMessageBytesHeader(t *testing.T) {
	headers := http.Header{}
	SetOpenAIWSClientMaxMessageBytesHeader(headers, 64*wsLimitTestMiB)
	require.Equal(t, "67108864", headers.Get(OpenAIWSMaxMessageBytesHeader))

	empty := http.Header{}
	SetOpenAIWSClientMaxMessageBytesHeader(empty, 0)
	require.Empty(t, empty.Get(OpenAIWSMaxMessageBytesHeader))
	SetOpenAIWSClientMaxMessageBytesHeader(nil, 64*wsLimitTestMiB)
}

func openAIWSLimitHeader(value string) http.Header {
	headers := http.Header{}
	headers.Set(OpenAIWSMaxMessageBytesHeader, value)
	return headers
}

const wsLimitTestMiB = int64(1024 * 1024)
