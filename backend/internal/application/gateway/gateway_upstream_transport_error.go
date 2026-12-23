package gateway

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
)

var gatewayTransportFailoverBody = []byte(`{"type":"error","error":{"type":"upstream_error","message":"Upstream request failed"}}`)

// The handler owns retries and the final protocol envelope. A transport failure
// has produced no upstream content and must leave the client response uncommitted.
func (s *GatewayService) handleUpstreamTransportError(ctx context.Context, c *gin.Context, account *domain.Account, err error, event domain.OpsUpstreamErrorEvent) error {
	if gatewayprotocol.IsClientCanceledTransportError(ctx, err) {
		return err
	}
	safeErr := upstreamerror.SanitizeUpstreamErrorMessage(err.Error())
	ops.InternalSetOpsUpstreamError(c, 0, safeErr, "")
	event.Platform, event.AccountID, event.AccountName = account.Platform, account.ID, account.Name
	event.UpstreamStatusCode, event.Kind, event.Message = 0, "request_error", safeErr
	ops.AppendOpsUpstreamError(c, event)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) && ctx != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return err
	}
	ScheduleOllamaCloudUsageActivity(s.deferredService, account)
	if cooldown := gatewayprotocol.ClassifyOpenAITransportError(err).CooldownDuration(); cooldown > 0 && s.accountRepo != nil && appscheduler.GlobalTempUnschedulableEnabled(ctx, s.settingService) {
		stateCtx, cancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
		defer cancel()
		until := time.Now().Add(cooldown)
		reason := "upstream transport error (proxy/network): " + safeErr
		if writeErr := s.accountRepo.SetTempUnschedulable(stateCtx, account.ID, until, reason); writeErr != nil {
			logger.LegacyPrintf("service.gateway", "gateway.account_temp_unschedule_transport_failed account=%d error=%v", account.ID, writeErr)
		} else {
			logger.LegacyPrintf("service.gateway", "gateway.account_temp_unscheduled_transport account=%d until=%s", account.ID, until.UTC().Format(time.RFC3339))
		}
	}
	return &domain.UpstreamFailoverError{StatusCode: http.StatusBadGateway, ResponseBody: gatewayTransportFailoverBody}
}
