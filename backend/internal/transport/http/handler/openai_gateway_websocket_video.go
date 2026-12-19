package handler

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func isClientVideoReadPayload(payload []byte) bool {
	return openaivideo.ClientRead(payload)
}

func (h *OpenAIGatewayHandler) validateClientVideoWS(
	c *gin.Context,
	reqLog *zap.Logger,
	apiKey *domain.APIKey,
	subject middleware2.AuthSubject,
	model string,
	payload []byte,
) error {
	var moderator openaivideo.FrameModeratorFunc
	if h.securityAuditCoordinator != nil || h.contentModerationService != nil {
		moderator = h.videoFrameModerator(c, reqLog, apiKey, subject, model, false)
	}
	return openaivideo.CheckClientInput(c.Request.Context(), payload, moderator)
}
