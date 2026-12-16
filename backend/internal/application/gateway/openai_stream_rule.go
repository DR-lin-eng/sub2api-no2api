package gateway

import (
	"context"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func openAIStreamUpstreamErrorStatus(payload []byte) int {
	for _, path := range [...]string{"response.error.status_code", "response.error.status", "error.status_code", "error.status", "status_code", "status"} {
		if status := int(gjson.GetBytes(payload, path).Int()); status >= 400 && status <= 599 {
			return status
		}
	}
	return 0
}

// applyOpenAIStreamFailureTempUnschedRules excludes output and instructions from rule matching.
func (s *OpenAIGatewayService) applyOpenAIStreamFailureTempUnschedRules(c *gin.Context, account *domain.Account, payload []byte, model string) bool {
	if s == nil || s.rateLimitService == nil || account == nil ||
		gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) || !account.IsTempUnschedulableEnabled() {
		return false
	}
	status := openAIStreamUpstreamErrorStatus(payload)
	if status == 0 {
		status = OpenAIStreamFailedEventSemanticStatus(payload, "")
	}
	if !account.ShouldHandleErrorCode(status) {
		return false
	}
	errorValue := gjson.GetBytes(payload, "response.error")
	if !errorValue.IsObject() {
		errorValue = gjson.GetBytes(payload, "error")
	}
	if !errorValue.IsObject() {
		return false
	}
	body, err := jsonx.Marshal(map[string]any{"error": errorValue.Value()})
	if err != nil || !scheduler.TempUnschedRulesApply(account, status, body, model) {
		return false
	}
	parent := context.Background()
	if c != nil && c.Request != nil {
		parent = context.WithoutCancel(c.Request.Context())
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	return s.rateLimitService.TryTempUnschedulable(ctx, account, status, body, model)
}
