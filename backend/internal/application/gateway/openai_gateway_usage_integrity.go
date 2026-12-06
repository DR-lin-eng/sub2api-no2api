package gateway

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

const (
	grokMissingUsageErrorCode = "grok_missing_usage"
	grokMissingUsageMessage   = "xAI upstream returned a successful chat completion without billable usage"
)

func hasBillableGrokChatUsage(usage domain.OpenAIUsage) bool {
	return usage.InputTokens > 0 ||
		usage.OutputTokens > 0 ||
		usage.CacheCreationInputTokens > 0 ||
		usage.CacheReadInputTokens > 0
}

func requiresBillableGrokChatUsage(account *domain.Account, models ...string) bool {
	if account != nil && account.Platform == domain.PlatformGrok {
		return true
	}
	for _, model := range models {
		if isGrokChatModelName(model) {
			return true
		}
	}
	return false
}

func isGrokChatModelName(model string) bool {
	model = strings.TrimSpace(model)
	if separator := strings.LastIndexByte(model, '/'); separator >= 0 {
		model = strings.TrimSpace(model[separator+1:])
	}
	if strings.EqualFold(model, "grok") {
		return true
	}
	return len(model) > len("grok-") && strings.EqualFold(model[:len("grok-")], "grok-")
}

func newGrokMissingUsageFailoverError(c *gin.Context, account *domain.Account, upstreamRequestID string) *domain.UpstreamFailoverError {
	accountID := int64(0)
	accountName := ""
	if account != nil {
		accountID = account.ID
		accountName = account.Name
	}

	ops.InternalSetOpsUpstreamError(c, http.StatusBadGateway, grokMissingUsageMessage, "")
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform:           domain.PlatformGrok,
		AccountID:          accountID,
		AccountName:        accountName,
		UpstreamStatusCode: http.StatusBadGateway,
		UpstreamRequestID:  strings.TrimSpace(upstreamRequestID),
		Kind:               "failover",
		Message:            grokMissingUsageMessage,
	})

	body, _ := json.Marshal(gin.H{
		"error": gin.H{
			"type":    "upstream_error",
			"code":    grokMissingUsageErrorCode,
			"message": grokMissingUsageMessage,
		},
	})
	headers := http.Header{}
	if requestID := strings.TrimSpace(upstreamRequestID); requestID != "" {
		headers.Set("x-request-id", requestID)
	}
	return &domain.UpstreamFailoverError{
		StatusCode:      http.StatusBadGateway,
		ResponseBody:    body,
		ResponseHeaders: headers,
	}
}
