package gemini

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

var geminiTransportFailoverBody = []byte(`{"error":{"code":502,"message":"Upstream request failed","status":"INTERNAL"}}`)

// handleUpstreamTransportError handles a Gemini round-trip that returned no HTTP
// status (proxy/DNS/TCP/TLS/header timeout). It never retries on the same account
// and never writes the response: non-canceled errors become *UpstreamFailoverError
// so the handler fails over; durable faults temporarily unschedule the account.
func (s *GeminiMessagesCompatService) handleUpstreamTransportError(ctx context.Context, c *gin.Context, account *domain.Account, err error) error {
	if gatewayprotocol.IsClientCanceledTransportError(ctx, err) {
		return err
	}
	safeErr := upstreamerror.SanitizeUpstreamErrorMessage(err.Error())
	ops.InternalSetOpsUpstreamError(c, 0, safeErr, "")
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform:           account.Platform,
		AccountID:          account.ID,
		AccountName:        account.Name,
		UpstreamStatusCode: 0,
		Kind:               "request_error",
		Message:            safeErr,
	})
	if errors.Is(err, context.DeadlineExceeded) && ctx != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return err
	}
	if cooldown := gatewayprotocol.ClassifyOpenAITransportError(err).CooldownDuration(); cooldown > 0 {
		s.tempUnscheduleTransportError(ctx, account, safeErr, cooldown)
	}
	return &domain.UpstreamFailoverError{
		StatusCode:   http.StatusBadGateway,
		ResponseBody: geminiTransportFailoverBody,
	}
}

func (s *GeminiMessagesCompatService) tempUnscheduleTransportError(ctx context.Context, account *domain.Account, safeErr string, duration time.Duration) {
	if s == nil || s.accountRepo == nil || account == nil {
		return
	}
	until := time.Now().Add(duration)
	reason := "upstream transport error (proxy/network): " + safeErr
	bgCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), gatewayprotocol.OpenAIAccountStateUpdateTimeout)
	defer cancel()
	log := logger.L().With(zap.String("component", "service.gemini_messages_compat"))
	if err := s.accountRepo.SetTempUnschedulable(bgCtx, account.ID, until, reason); err != nil {
		log.Warn("gemini.account_temp_unschedule_transport_failed", zap.Int64("account_id", account.ID), zap.Error(err))
		return
	}
	log.Warn("gemini.account_temp_unscheduled_transport",
		zap.Int64("account_id", account.ID),
		zap.String("account_name", account.Name),
		zap.Time("until", until),
		zap.String("reason", reason),
	)
}
