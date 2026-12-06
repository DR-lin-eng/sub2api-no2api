package gateway

import (
	"context"
	"errors"
	"net/http"
	"strings"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

// The canonical body retains the downstream stream flag; OAuth preparation has
// already set stream=true in body. Keep this recovery specific to HTTP JSON
// callers whose prewarm opt-in selected WS instead of the usual HTTP upstream.
func (s *OpenAIGatewayService) prepareOpenAIWSNonStreamingHTTPFallback(
	ctx context.Context, c *gin.Context, account *domain.Account, wsErr error, body, canonicalBody []byte,
) bool {
	if account == nil || !account.IsCodexPrewarmContinuationEnabled() ||
		openAIOriginalRequestStream(c) || !openAIOriginalRequestStreamPresent(c, canonicalBody) ||
		!s.openAIWSHTTPRecoveryAllowed(ctx, c, account, body, canonicalBody) {
		return false
	}
	status := http.StatusBadGateway
	var failover *domain.UpstreamFailoverError
	var fallback *openaiws.OpenAIWSFallbackError
	switch {
	case errors.As(wsErr, &failover):
		if failover.StatusCode < 500 || failover.StatusCode > 599 || failover.SafeToFailoverAfterWrite ||
			failover.Reason == gatewayprotocol.OpenAIWorkspaceRoutingFailureReason ||
			isOpenAIOAuthPrincipalChangedError(wsErr) {
			return false
		}
		if _, policy := openAIUpstreamPolicyErrorDetails(failover.ResponseBody); policy {
			return false
		}
		status = failover.StatusCode
	case errors.As(wsErr, &fallback):
		switch strings.TrimPrefix(strings.TrimSpace(fallback.Reason), "prewarm_") {
		case "upstream_5xx", "upstream_error_event":
		default:
			return false
		}
	default:
		return false
	}
	s.markOpenAIWSHTTPRecovery(c, account, body, "ws_non_stream_transient_http")
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform: account.Platform, AccountID: account.ID, AccountName: account.Name,
		UpstreamStatusCode: status, Kind: "ws_http_fallback", Stage: "websocket",
		Reason: "non_stream_transient", Message: "Upstream WebSocket temporarily unavailable; recovering non-streaming request through HTTP",
	})
	return true
}
