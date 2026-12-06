package openaiws

import (
	"errors"
	"net/http"
	"strings"
)

const OpenAIWSAuthenticationFailureClientMessage = "Upstream websocket authentication failed"

func OpenAIWSDialAuthStatus(err error) int {
	if err == nil {
		return 0
	}
	var fallbackErr *OpenAIWSFallbackError
	if errors.As(err, &fallbackErr) && fallbackErr != nil &&
		strings.TrimPrefix(strings.TrimSpace(fallbackErr.Reason), "prewarm_") != "auth_failed" {
		return 0
	}
	var dialErr *OpenAIWSDialError
	if !errors.As(err, &dialErr) || dialErr == nil {
		return 0
	}
	statusCode := dialErr.StatusCode
	if statusCode == 0 {
		errorText := dialErr.Error()
		if dialErr.Err != nil {
			errorText += " " + dialErr.Err.Error()
		}
		lowerErr := strings.ToLower(strings.TrimSpace(errorText))
		if strings.Contains(lowerErr, "got 401") || strings.Contains(lowerErr, "status=401") {
			statusCode = http.StatusUnauthorized
		} else if strings.Contains(lowerErr, "got 403") || strings.Contains(lowerErr, "status=403") {
			statusCode = http.StatusForbidden
		}
	}
	if statusCode != http.StatusUnauthorized && statusCode != http.StatusForbidden {
		return 0
	}
	return statusCode
}
