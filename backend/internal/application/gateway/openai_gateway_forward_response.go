package gateway

import (
	"context"
	"net/http"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

// Complete response ownership and quota observation only after a successful
// HTTP terminal response; rejected attempts must not become continuation state.
func (s *OpenAIGatewayService) completeOpenAIHTTPResponse(ctx context.Context, c *gin.Context, account *domain.Account, headers http.Header, responseID string) {
	s.bindStagedOpenAICodexTurnState(c, account, headers)
	s.bindHTTPResponseAccount(ctx, c, account, responseID)
	// Shadow quota snapshots are owned by their explicit usage query.
	if account.Type == domain.AccountTypeOAuth && !account.IsShadow() {
		if snapshot := gatewayprotocol.ParseCodexRateLimitHeaders(headers); snapshot != nil {
			s.updateCodexUsageSnapshot(ctx, account.ID, snapshot)
		}
	}
}
