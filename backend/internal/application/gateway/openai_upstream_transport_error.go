package gateway

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

var openAIPassthroughTransportRetryBackoffs = [...]time.Duration{
	200 * time.Millisecond,
	500 * time.Millisecond,
	1 * time.Second,
}

type openAITransportContextKey string

const openAITransportRetryCandidateContextKey openAITransportContextKey = "openai_transport_retry_candidate"

const openAITransportTimeoutPendingContextKey = "openai_transport_timeout_pending"

func withOpenAITransportRetryCandidate(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, openAITransportRetryCandidateContextKey, true)
}

func isOpenAITransportRetryCandidate(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	value, _ := ctx.Value(openAITransportRetryCandidateContextKey).(bool)
	return value
}

func markOpenAITransportTimeoutPending(c *gin.Context) {
	if c != nil {
		c.Set(openAITransportTimeoutPendingContextKey, true)
	}
}

func resetOpenAITransportRetryState(c *gin.Context) {
	if c != nil {
		c.Set(openAITransportTimeoutPendingContextKey, false)
	}
}

func openAITransportTimeoutPending(c *gin.Context) bool {
	if c == nil {
		return false
	}
	value, _ := c.Get(openAITransportTimeoutPendingContextKey)
	pending, _ := value.(bool)
	return pending
}

// openAITransportFailoverBody is the internal OpenAI-format envelope attached
// to a transport-level failover error. It is retained for classification and
// ops diagnostics; the HTTP/WS handlers replace it with a local terminal
// message if all safe account attempts are exhausted.
var openAITransportFailoverBody = []byte(`{"error":{"type":"upstream_error","message":"Upstream request failed"}}`)

func isOpenAITransportTimeout(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func waitOpenAITransportRetry(ctx context.Context, delay time.Duration) error {
	if ctx == nil {
		ctx = context.Background()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *OpenAIGatewayService) handleOpenAIUpstreamTransportError(ctx context.Context, c *gin.Context, account *domain.Account, err error, passthrough bool) error {
	if IsOpenAIDispatchStopped(err) || isOpenAIOAuthPrincipalChangedError(err) {
		return err
	}
	if limited := openAIOAuthGatewayRateLimitFailover(err); limited != nil {
		return limited
	}
	if isDistillationGroupRequest(c, account) {
		return fmt.Errorf("upstream transport failed: %w", err)
	}
	if gatewayprotocol.IsClientCanceledTransportError(ctx, err) {
		return err
	}
	safeErr := upstreamerror.SanitizeUpstreamErrorMessage(err.Error())
	if passthrough && isOpenAITransportRetryCandidate(ctx) && isOpenAITransportTimeout(err) && !accounttransport.IsOpenAIStreamResponseHeaderTimeout(err) {
		markOpenAITransportTimeoutPending(c)
	}
	ops.InternalSetOpsUpstreamError(c, 0, safeErr, "")
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform:           account.Platform,
		AccountID:          account.ID,
		AccountName:        account.Name,
		UpstreamStatusCode: 0,
		Passthrough:        passthrough,
		Kind:               "request_error",
		Message:            safeErr,
	})

	// Client disconnected: do NOT fail over to another account and do NOT evict
	// this one — the upstream never had a chance to exhibit a fault.
	if errors.Is(err, context.Canceled) {
		return err
	}

	// Transport attempt reached the network path; count as Ollama Cloud activity.
	if s != nil {
		ScheduleOllamaCloudUsageActivity(s.deferredService, account)
	}

	// A streaming response-header timeout is a soft scheduling signal. Keep the
	// account schedulable and let the bounded degradation state reduce only its
	// stream priority until a recovery response succeeds.
	if accounttransport.IsOpenAIStreamResponseHeaderTimeout(err) {
		snapshot := s.recordOpenAIStreamResponseHeaderTimeout(account.ID, time.Now())
		if snapshot.Degraded {
			logger.L().With(zap.String("component", "service.openai_gateway")).Warn(
				"openai.stream_account_degraded",
				zap.Int64("account_id", account.ID),
				zap.String("account_name", account.Name),
				zap.Int("level", snapshot.Level),
				zap.Int("consecutive_timeouts", snapshot.ConsecutiveTimeouts),
				zap.Time("next_probe_at", snapshot.NextProbeAt),
			)
		}
	} else if isOpenAITransportTimeout(err) && (!passthrough || !isOpenAITransportRetryCandidate(ctx)) {
		// Dial/TLS/caller-context timeouts keep their existing short runtime
		// cooldown. Passthrough retries defer this block until the request-wide
		// replay budget is exhausted, so a successful same-account retry does not
		// evict a recovered account.
		s.BlockAccountScheduling(account, time.Now().Add(gatewayprotocol.OpenAITransportTimeoutRuntimeCooldown), "transport_timeout")
	}

	class := gatewayprotocol.ClassifyOpenAITransportError(err)
	// A pool-mode upstream (e.g. a restarting self-hosted cluster) recovers on
	// its own, so reachability failures only fail the attempt over. Rejected
	// proxy credentials are a local configuration fault and still cool down.
	if class == gatewayprotocol.OpenAITransportReachability && account.IsPoolMode() {
		class = gatewayprotocol.OpenAITransportTransient
	}
	if cooldown := class.CooldownDuration(); cooldown > 0 {
		s.tempUnscheduleOpenAITransportError(ctx, account, safeErr, cooldown)
	}

	return &domain.UpstreamFailoverError{
		StatusCode:   http.StatusBadGateway,
		ResponseBody: openAITransportFailoverBody,
	}
}

// tempUnscheduleOpenAITransportError marks an account temporarily unschedulable
// after a durable transport failure, both persistently (DB, survives restart)
// and in-memory (immediate scheduler effect before the DB/account cache propagates).
//
// Log semantics:
//   - "openai.account_temp_unscheduled_transport" — emitted ONLY after a
//     successful DB write (both in-memory + persisted).
//   - "openai.account_temp_unscheduled_transport_memory_only" — emitted when
//     accountRepo is nil (in-memory only; no persistence).
//   - "openai.account_temp_unscheduled_transport_failed" — DB write attempted
//     but returned an error.
func (s *OpenAIGatewayService) tempUnscheduleOpenAITransportError(ctx context.Context, account *domain.Account, safeErr string, duration time.Duration) {
	if s == nil || account == nil || duration <= 0 {
		return
	}
	if s.cfg != nil && s.cfg.Gateway.DisableOpenAITransportErrorCooldown {
		return
	}
	if !appscheduler.GlobalTempUnschedulableEnabled(ctx, s.settingService) {
		return
	}
	until := time.Now().Add(duration)
	reason := "upstream transport error (proxy/network): " + safeErr

	// Immediate in-memory block (honoured by the scheduler at selection time),
	// effective even if the DB write below fails or the account cache lags.
	s.BlockAccountScheduling(account, until, "transport_error")

	if s.accountRepo == nil {
		// No DB configured — block is in-memory only; emit a distinct event so
		// operators are not misled into thinking the block survived a restart.
		logger.L().With(zap.String("component", "service.openai_gateway")).Warn(
			"openai.account_temp_unscheduled_transport_memory_only",
			zap.Int64("account_id", account.ID),
			zap.String("account_name", account.Name),
			zap.String("platform", account.Platform),
			zap.Time("until", until),
			zap.String("reason", reason),
		)
		return
	}

	bgCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), gatewayprotocol.OpenAIAccountStateUpdateTimeout)
	defer cancel()
	if err := s.accountRepo.SetTempUnschedulable(bgCtx, account.ID, until, reason); err != nil {
		logger.L().With(zap.String("component", "service.openai_gateway")).Warn(
			"openai.account_temp_unscheduled_transport_failed",
			zap.Int64("account_id", account.ID),
			zap.Error(err),
		)
		return
	}

	// DB write succeeded: both in-memory and persisted.
	logger.L().With(zap.String("component", "service.openai_gateway")).Warn(
		"openai.account_temp_unscheduled_transport",
		zap.Int64("account_id", account.ID),
		zap.String("account_name", account.Name),
		zap.String("platform", account.Platform),
		zap.Time("until", until),
		zap.String("reason", reason),
	)
}
