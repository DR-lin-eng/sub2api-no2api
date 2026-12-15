package protocol

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/tidwall/gjson"
)

// OpenAIRefreshRejection reads the issuer's status and bounded code, not
// the local HTTP error status (normally 502). Other providers are ignored.
func OpenAIRefreshRejection(err error) (int, string) {
	var app *infraerrors.ApplicationError
	if !errors.As(err, &app) || app == nil ||
		(app.Reason != "OPENAI_OAUTH_TOKEN_REFRESH_FAILED" && app.Reason != "OPENAI_SIWC_TOKEN_FAILED") {
		return 0, ""
	}
	status, _ := strconv.Atoi(app.Metadata["upstream_status"])
	return status, app.Metadata["upstream_error_code"]
}

func IsOpenAIRefreshWorkspaceIPDenied(err error) bool {
	status, code := OpenAIRefreshRejection(err)
	return status == http.StatusUnauthorized && code == "ip_not_authorized"
}

func IsOpenAIRefreshTemporary(err error) bool {
	status, _ := OpenAIRefreshRejection(err)
	return status == http.StatusTooManyRequests || (status >= 500 && status <= 599)
}

// OpenAIAuthRetryAfter reads only the validated delay carried by the error
// envelope. Other OAuth providers and unrelated errors retain their policy.
func OpenAIAuthRetryAfter(err error) time.Duration {
	var app *infraerrors.ApplicationError
	if !errors.As(err, &app) || app == nil || !strings.HasPrefix(app.Reason, "OPENAI_") {
		return 0
	}
	seconds, parseErr := strconv.ParseUint(app.Metadata["retry_after_seconds"], 10, 32)
	if parseErr != nil || seconds > 7*24*60*60 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// OpenAIAuthenticatedError preserves the existing local error contract and
// adds only bounded, non-secret diagnostics. Never echo a token or usage body.
func OpenAIAuthenticatedError(localStatus int, reason, operation string, status int, headers http.Header, body []byte) *infraerrors.ApplicationError {
	code := openAIAuthErrorCode(status, body)
	meta := map[string]string{"upstream_status": strconv.Itoa(status), "upstream_error_code": code}
	if delay := OpenAIAuthRetryAfterSeconds(headers); delay > 0 {
		meta["retry_after_seconds"] = strconv.Itoa(delay)
	}
	return infraerrors.Newf(localStatus, reason, "%s: status %d, code %s", operation, status, code).WithMetadata(meta)
}

func openAIAuthErrorCode(status int, body []byte) string {
	if !gjson.ValidBytes(body) {
		return "oauth_error"
	}
	if IsOpenAIWorkspaceIPResponse(status, body) {
		return "ip_not_authorized"
	}
	// Keep the codes used for permanent-failure and refresh-race decisions,
	// including providers that return the OAuth error as a string.
	code := strings.TrimSpace(gjson.GetBytes(body, "error.code").String())
	if code == "" {
		if field := gjson.GetBytes(body, "error"); field.Type == gjson.String {
			code = strings.TrimSpace(field.Str)
		} else {
			code = strings.TrimSpace(gjson.GetBytes(body, "detail.code").String())
		}
	}
	code = strings.ToLower(code)
	switch code {
	case "invalid_grant", "invalid_client", "unauthorized_client", "invalid_refresh_token", "token_expired",
		"refresh_token_reused", "refresh_token_invalidated", "app_session_terminated", "access_denied",
		"invalid_scope", "token_revoked", "token_invalidated", "deactivated_workspace", "account_deactivated",
		"account_disabled", "organization_deactivated", "rate_limit_exceeded", "insufficient_quota",
		"usage_limit_reached", "temporarily_unavailable", "server_error", "invalid_request":
		return code
	}
	return "oauth_error"
}

// OpenAIAuthRetryAfterSeconds accepts a single positive delay or a future
// HTTP date. Match the gateway's seven-day bound on public retry hints.
func OpenAIAuthRetryAfterSeconds(headers http.Header) int {
	values := headers.Values("Retry-After")
	if len(values) != 1 || len(values[0]) > 128 || strings.ContainsAny(values[0], "\r\n") {
		return 0
	}
	raw := strings.TrimSpace(values[0])
	const maxDelay = 7 * 24 * time.Hour
	if seconds, err := strconv.ParseUint(raw, 10, 32); err == nil && seconds <= uint64(maxDelay/time.Second) {
		return int(seconds)
	}
	if until, err := http.ParseTime(raw); err == nil {
		if delay := time.Until(until); delay > 0 && delay <= maxDelay {
			return int((delay + time.Second - 1) / time.Second)
		}
	}
	return 0
}
