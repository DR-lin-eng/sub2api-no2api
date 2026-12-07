package antigravity

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"net/http"
	"strings"
)

func (s *AntigravityGatewayService) cooldownAndSwitchAntigravity429(
	p AntigravityRetryLoopParams, resp *http.Response, respBody []byte, explicitRetryAfter bool,
) *smartRetryResult {
	reason := "quota_exhausted"
	switchErr := &AntigravityAccountSwitchError{
		OriginalAccountID: p.account.ID,
		RateLimitedModel:  p.requestedModel,
		IsStickySession:   p.isStickySession,
	}
	if explicitRetryAfter {
		reason = "retry_after"
		// Keep the actual 429 so selection exhaustion never treats it as a
		// capacity 503 and retries the single account before its deadline.
		switchErr.upstream429 = &domain.UpstreamFailoverError{
			StatusCode:        resp.StatusCode,
			ResponseBody:      respBody,
			ResponseHeaders:   resp.Header.Clone(),
			ForceCacheBilling: p.isStickySession,
		}
	}
	logger.LegacyPrintf("service.antigravity_gateway", "%s status=%d %s account=%d body=%s (cool down and switch account, skip same-account retries)",
		p.prefix, resp.StatusCode, reason, p.account.ID, gatewayprotocol.TruncateForLog(respBody, 200))
	// Preserve the upstream 429 in the diagnostic event when the caller switches accounts.
	ops.AppendOpsUpstreamError(p.c, domain.OpsUpstreamErrorEvent{
		Platform:           p.account.Platform,
		AccountID:          p.account.ID,
		AccountName:        p.account.Name,
		UpstreamStatusCode: resp.StatusCode,
		UpstreamRequestID:  resp.Header.Get("x-request-id"),
		Kind:               "failover",
		Message:            upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(gatewayprotocol.ExtractAntigravityErrorMessage(respBody))),
		Detail:             s.getUpstreamErrorDetail(respBody),
	})
	s.applyAntigravity429Cooldown(p, resp, respBody)
	s.clearStickySession(p.ctx, p.groupID, p.sessionHash)
	return &smartRetryResult{
		action:      smartRetryActionBreakWithResp,
		switchError: switchErr,
	}
}

func (s *AntigravityGatewayService) applyAntigravity429Cooldown(p AntigravityRetryLoopParams, resp *http.Response, body []byte) {
	if isBareAntigravity429(resp.StatusCode, resp.Header, body) && !claimBare429Cooldown(p.c, p.account.ID) {
		return
	}
	p.handleError(p.ctx, p.prefix, p.account, resp.StatusCode, resp.Header, body, p.requestedModel, p.groupID, p.sessionHash, p.isStickySession)
}
