package domain

import (
	"fmt"
	"strings"
)

func IsOpenAIQuotaModelRateLimitReason(raw any) bool {
	reason := strings.TrimSpace(fmt.Sprint(raw))
	return reason == OpenAIModelRateLimitReason || strings.HasPrefix(reason, OpenAIModelRateLimitReason+":")
}
