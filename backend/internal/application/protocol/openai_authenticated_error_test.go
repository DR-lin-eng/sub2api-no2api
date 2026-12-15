package protocol

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/stretchr/testify/require"
)

func TestOpenAIAuthErrorCarriesOnlyKnownFields(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
	}{
		{`{"error":"invalid_grant","error_description":"private-data"}`, "invalid_grant"},
		{`{"error":{"code":"refresh_token_reused","message":"private-data"}}`, "refresh_token_reused"},
		{`{"error":{"type":"ip_not_authorized","message":"private-data"}}`, "ip_not_authorized"},
		{`{"detail":{"code":"invalid_refresh_token","detail":"private-data"}}`, "invalid_refresh_token"},
		{`{"error":{"code":"rate_limit_exceeded"}}`, "rate_limit_exceeded"},
		{`{"error":{"code":"insufficient_quota"}}`, "insufficient_quota"},
		{`{"error":{"code":"private-data","message":"invalid_grant"}}`, "oauth_error"},
		{`{"error":"invalid_grant"}private-data`, "oauth_error"},
		{"private-data", "oauth_error"},
	} {
		err := OpenAIAuthenticatedError(502, "OPENAI_OAUTH_TOKEN_REFRESH_FAILED", "refresh failed", 401,
			http.Header{"Retry-After": {"15"}, "Set-Cookie": {"private-data"}}, []byte(tc.raw))
		require.Equal(t, 502, infraerrors.Code(err))
		require.Equal(t, tc.want, err.Metadata["upstream_error_code"])
		require.Equal(t, "401", err.Metadata["upstream_status"])
		require.NotContains(t, err.Error(), "private-data")
		require.Equal(t, 15*time.Second, OpenAIAuthRetryAfter(fmt.Errorf("wrapped: %w", err)))
	}
}

func TestOpenAIAuthRetryAfterValidation(t *testing.T) {
	for _, value := range []string{"", "-1", "1.5", "NaN", "604801", "1\r\nSet-Cookie: private", "18446744073709551615", "later", time.Now().Add(-time.Minute).UTC().Format(http.TimeFormat)} {
		require.Zero(t, OpenAIAuthRetryAfterSeconds(http.Header{"Retry-After": {value}}))
	}
	require.Zero(t, OpenAIAuthRetryAfterSeconds(http.Header{"Retry-After": {"1", "2"}}))
	require.Equal(t, 604800, OpenAIAuthRetryAfterSeconds(http.Header{"Retry-After": {"604800"}}))
	until := time.Now().Add(80 * time.Second).UTC().Format(http.TimeFormat)
	delay := OpenAIAuthRetryAfterSeconds(http.Header{"Retry-After": {until}})
	require.Positive(t, delay)
	require.LessOrEqual(t, delay, 80)
	other := infraerrors.New(429, "OTHER", "limited").WithMetadata(map[string]string{"retry_after_seconds": "30"})
	require.Zero(t, OpenAIAuthRetryAfter(other))
}
