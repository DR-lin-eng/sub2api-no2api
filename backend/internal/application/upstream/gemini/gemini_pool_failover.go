package gemini

import (
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
)

const geminiCustomCodeSkippedClientMessage = "Upstream gateway error"

// poolModeSkippedFailoverError turns a skipped custom error policy into the
// standard pool retry/failover contract. A nil account or a status that is not
// eligible for failover leaves the existing passthrough behavior unchanged.
func (s *GeminiMessagesCompatService) poolModeSkippedFailoverError(
	c *gin.Context,
	account *domain.Account,
	statusCode int,
	respBody []byte,
	upstreamRequestID string,
) *domain.UpstreamFailoverError {
	if account == nil || !account.IsPoolMode() || !s.shouldFailoverGeminiUpstreamError(statusCode) {
		return nil
	}

	upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody)))
	upstreamDetail := ""
	if s != nil && s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = ops.TruncateString(string(respBody), maxBytes)
	}
	if c != nil {
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: statusCode,
			UpstreamRequestID:  upstreamRequestID,
			Kind:               "failover",
			Message:            upstreamMsg,
			Detail:             upstreamDetail,
		})
	}
	return &domain.UpstreamFailoverError{
		StatusCode:             statusCode,
		ResponseBody:           respBody,
		RetryableOnSameAccount: account.IsPoolModeRetryableStatus(statusCode),
	}
}

// skippedErrorPolicyFailoverError applies the same failover decision to both
// pool-mode and custom-error-code-skipped accounts. Skipping local account
// state updates must not turn a retryable upstream failure into a hard 500.
func (s *GeminiMessagesCompatService) skippedErrorPolicyFailoverError(
	c *gin.Context,
	account *domain.Account,
	statusCode int,
	respBody []byte,
	upstreamRequestID string,
) *domain.UpstreamFailoverError {
	// Keep the established pool helper as the single implementation for pool
	// accounts while extending skipped-policy failover to custom-code accounts.
	if account != nil && account.IsPoolMode() {
		return s.poolModeSkippedFailoverError(c, account, statusCode, respBody, upstreamRequestID)
	}
	if account == nil || !s.shouldFailoverGeminiUpstreamError(statusCode) {
		return nil
	}

	upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody)))
	upstreamDetail := ""
	if s != nil && s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = ops.TruncateString(string(respBody), maxBytes)
	}
	if c != nil {
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: statusCode,
			UpstreamRequestID:  upstreamRequestID,
			Kind:               "failover",
			Message:            upstreamMsg,
			Detail:             upstreamDetail,
		})
	}
	return &domain.UpstreamFailoverError{
		StatusCode:             statusCode,
		ResponseBody:           respBody,
		RetryableOnSameAccount: account.IsPoolMode() && account.IsPoolModeRetryableStatus(statusCode),
	}
}

// recordGeminiCustomCodeSkippedError records the real upstream failure while
// the client receives a stable generic error. This keeps custom-code policy
// details private without losing observability.
func (s *GeminiMessagesCompatService) recordGeminiCustomCodeSkippedError(
	c *gin.Context,
	account *domain.Account,
	statusCode int,
	upstreamRequestID string,
	body []byte,
) error {
	if account == nil {
		return fmt.Errorf("gemini upstream error: %d (not in custom error codes)", statusCode)
	}
	upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(body)))
	upstreamDetail := ""
	if s != nil && s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = ops.TruncateString(string(body), maxBytes)
	}
	ops.InternalSetOpsUpstreamError(c, statusCode, upstreamMsg, upstreamDetail)
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform:           account.Platform,
		AccountID:          account.ID,
		AccountName:        account.Name,
		UpstreamStatusCode: statusCode,
		UpstreamRequestID:  upstreamRequestID,
		Kind:               "http_error",
		Message:            upstreamMsg,
		Detail:             upstreamDetail,
	})
	if upstreamMsg == "" {
		return fmt.Errorf("gemini upstream error: %d (not in custom error codes)", statusCode)
	}
	return fmt.Errorf("gemini upstream error: %d (not in custom error codes) message=%s", statusCode, upstreamMsg)
}
