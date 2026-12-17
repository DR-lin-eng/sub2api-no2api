package gateway

import (
	"net/http"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

// Keep protocol conversion separate from account policy. A model or account
// already cooled by the terminal frame may not be retried on this attempt.
func (s *OpenAIGatewayService) compatStreamFailover(c *gin.Context, account *domain.Account, requestID string, payload []byte, message string, headers http.Header, blocked bool) *domain.UpstreamFailoverError {
	failure := s.newOpenAIStreamFailoverError(c, account, false, requestID, payload, message, headers)
	if blocked {
		failure.RetryableOnSameAccount = false
	}
	return failure
}
