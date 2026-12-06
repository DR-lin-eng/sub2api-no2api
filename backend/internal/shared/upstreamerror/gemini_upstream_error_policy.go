package upstreamerror

import (
	"regexp"
)

var (
	sensitiveQueryParamRegex = regexp.MustCompile(`(?i)([?&](?:key|client_secret|access_token|refresh_token)=)[^&"\s]+`)
	RetryInRegex             = regexp.MustCompile(`Please retry in ([0-9.]+)s`)
)

func SanitizeUpstreamErrorMessage(msg string) string {
	if msg == "" {
		return msg
	}
	return sensitiveQueryParamRegex.ReplaceAllString(msg, `$1***`)
}
