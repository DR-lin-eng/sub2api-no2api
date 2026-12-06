package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

func (s *OpenAIGatewayService) StartOpenAIResponsePreparationKeepalive(ctx context.Context, c *gin.Context, account *domain.Account, stream bool) func() {
	if !stream || account == nil || !account.IsOpenAI() || domain.OpenAIImageGenerationIntentFromContext(ctx) {
		return func() {}
	}
	return StartOpenAIResponsesSSEKeepalive(c, s.openAIStreamKeepaliveIntervalWithContext(ctx))
}
