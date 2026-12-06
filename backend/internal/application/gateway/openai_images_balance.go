package gateway

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// coolOpenAIImagesInsufficientBalance keeps an out-of-balance API-key account
// off the image scope for a short window. Pool-mode accounts stay request-local.
func (s *OpenAIGatewayService) coolOpenAIImagesInsufficientBalance(ctx context.Context, account *domain.Account) {
	if s == nil || s.accountRepo == nil || account == nil || account.IsPoolMode() {
		return
	}
	stateCtx, cancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
	defer cancel()
	resetAt := time.Now().Add(domain.OpenAIImagesBalanceCooldown)
	if err := s.accountRepo.SetModelRateLimit(stateCtx, account.ID, domain.OpenAIImageGenerationRateLimitKey, resetAt, domain.OpenAIImagesBalanceRateLimitReason); err != nil {
		slog.Warn("openai_images_balance_cooldown_failed", "account_id", account.ID, "error", err)
	}
}

func newOpenAIImagesInsufficientBalanceFailoverError(statusCode int, headers http.Header, body []byte) *domain.UpstreamFailoverError {
	return &domain.UpstreamFailoverError{
		StatusCode:        statusCode,
		ResponseHeaders:   headers.Clone(),
		ResponseBody:      body,
		Reason:            domain.OpenAIImagesInsufficientBalanceReason,
		ClientStatusCode:  http.StatusPaymentRequired,
		ClientMessage:     domain.OpenAIImagesInsufficientBalanceMessage,
		NextAccountAction: domain.NextAccountRetry,
	}
}
