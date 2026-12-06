package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Only actual error fields may match a capacity cooldown rule. Output and
// metadata can quote keywords and must never change account scheduling.
func openAICapacityShedRuleBody(payload []byte) []byte {
	fields := gjson.GetManyBytes(payload, "response.error", "error")
	for _, field := range fields {
		if field.IsObject() {
			return append(append([]byte(`{"error":`), field.Raw...), '}')
		}
	}
	flat := make(map[string]json.RawMessage)
	for _, key := range []string{"code", "type", "message", "param", "headers"} {
		if value := gjson.GetBytes(payload, key); value.Exists() {
			flat[key] = json.RawMessage(value.Raw)
		}
	}
	body, err := json.Marshal(map[string]any{"error": flat})
	if err != nil {
		return nil
	}
	return body
}

func (s *OpenAIGatewayService) applyOpenAICapacityModelCooldown(ctx context.Context, account *domain.Account, status int, payload []byte, model string) bool {
	if s == nil || s.rateLimitService == nil || account == nil || account.Platform != domain.PlatformOpenAI ||
		!account.IsTempUnschedulableEnabled() || strings.TrimSpace(model) == "" {
		return false
	}
	body := openAICapacityShedRuleBody(payload)
	matches := appscheduler.MatchTempUnschedulableRules(account, status, body)
	if len(matches) == 0 || matches[0].Rule.Scope != domain.TempUnschedScopeModel {
		return false
	}
	stateCtx, cancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
	defer cancel()
	return s.rateLimitService.HandleTempUnschedulable(stateCtx, account, status, body, model)
}

func (s *OpenAIGatewayService) applyOpenAICapacityModelCooldownForRequest(c *gin.Context, account *domain.Account, payload []byte, model string) bool {
	if !gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) {
		return false
	}
	ctx := context.Background()
	if c != nil && c.Request != nil {
		ctx = c.Request.Context()
	}
	return s.applyOpenAICapacityModelCooldown(ctx, account, http.StatusServiceUnavailable, payload, model)
}
