package gateway

import (
	"strings"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

func (s *OpenAIGatewayService) writeOpenAIWSFallbackErrorResponse(c *gin.Context, account *domain.Account, wsErr error) bool {
	if c == nil || c.Writer == nil {
		return false
	}
	StopOpenAICompactSSEKeepaliveCommitted(c)
	if ops.IsResponseCommitted(c) || openAIStreamClientOutputStarted(c, false) {
		return false
	}
	statusCode, errType, clientMessage, upstreamMessage, ok := openaiws.ResolveOpenAIWSFallbackErrorResponse(wsErr)
	if !ok {
		return false
	}
	if strings.TrimSpace(clientMessage) == "" {
		clientMessage = "Upstream request failed"
	}
	if strings.TrimSpace(upstreamMessage) == "" {
		upstreamMessage = clientMessage
	}

	ops.InternalSetOpsUpstreamError(c, statusCode, upstreamMessage, "")
	if account != nil {
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: statusCode,
			Kind:               "ws_error",
			Message:            upstreamMessage,
		})
	}
	ops.MarkResponseCommitted(c)
	if writeOpenAIResponsesErrorAfterKeepalive(c, statusCode, errType, clientMessage) {
		return true
	}
	c.JSON(statusCode, gin.H{
		"error": gin.H{
			"type":    errType,
			"message": clientMessage,
		},
	})
	return true
}
