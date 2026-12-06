package gateway

import (
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/gin-gonic/gin"
)

func observeAnthropicCompatibilityPayload(c *gin.Context, payload []byte) {
	observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	}
	observer.ObserveAnthropic(payload)
}
