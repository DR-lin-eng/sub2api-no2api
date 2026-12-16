package gateway

import (
	"context"
	"net/http"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

func (s *OpenAIGatewayService) applyCompatStreamTerminalAccountError(c *gin.Context, account *domain.Account, payload []byte, message string, headers http.Header, model string) {
	if s == nil || account == nil || gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) {
		return
	}
	if s.applyOpenAIStreamFailureTempUnschedRules(c, account, payload, model) {
		return
	}
	status := OpenAIStreamFailedEventSemanticStatus(payload, message)
	if status != http.StatusUnauthorized && status != http.StatusForbidden && status != http.StatusTooManyRequests {
		return
	}
	ctx := context.Background()
	if c != nil && c.Request != nil {
		ctx = context.WithoutCancel(c.Request.Context())
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	s.handleOpenAIAccountUpstreamError(ctx, account, status, headers, openAIStreamFailedEventPassthroughBody(payload, message), model)
}
