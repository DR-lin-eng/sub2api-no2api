package gateway

import (
	"net/http"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/gin-gonic/gin"
)

func stageOpenAIPassthroughResponseHeaders(src http.Header, filter *responseheaders.CompiledHeaderFilter) http.Header {
	staged := make(http.Header)
	gatewayprotocol.WriteOpenAIPassthroughResponseHeaders(staged, src, filter)
	return staged
}

func applyOpenAIPassthroughResponseHeaders(c *gin.Context, staged http.Header) {
	if c == nil || c.Writer == nil || staged == nil {
		return
	}
	for key, values := range staged {
		c.Writer.Header().Del(key)
		for _, value := range values {
			c.Writer.Header().Add(key, value)
		}
	}
}
