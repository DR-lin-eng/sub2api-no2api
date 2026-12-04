package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// openAITransportErrorTempUnschedDuration is how long an account is temporarily
// unscheduled after proxy credential rejection (matches tokenRefreshTempUnschedDuration).
// Reachability faults (DNS/TCP/routing) use a shorter 30s cooldown so brief proxy
// restarts or DNS blips recover automatically without stranding accounts for 10m.
const (
	openAITransportErrorTempUnschedDuration        = 10 * time.Minute
	openAITransportReachabilityTempUnschedDuration = 30 * time.Second
	openAITransportTimeoutRuntimeCooldown          = 30 * time.Second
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

// openAITransportErrorClass describes how to react to a transport-level upstream
// failure — i.e. the HTTP round-trip never completed (proxy / DNS / TCP / TLS
// error, no HTTP status code received).
type openAITransportErrorClass uint8

const (
	openAITransportTransient openAITransportErrorClass = iota
	openAITransportReachability
	openAITransportProxyAuth
)

// Persistent reports whether retrying the same proxy/account immediately is
// pointless and the account should be temporarily unscheduled.
func (c openAITransportErrorClass) Persistent() bool {
	return c != openAITransportTransient
}

// CooldownDuration returns the temporary unschedulable duration for persistent
// transport faults (0 for transient errors).
func (c openAITransportErrorClass) CooldownDuration() time.Duration {
	switch c {
	case openAITransportProxyAuth:
		return openAITransportErrorTempUnschedDuration
	case openAITransportReachability:
		return openAITransportReachabilityTempUnschedDuration
	default:
		return 0
	}
}

var openAIProxyAuthTransportErrorMarkers = []string{
	"authentication failed",         // SOCKS5 RFC1929 / proxy credentials rejected (expired account)
	"proxy authentication required", // HTTP proxy 407
}

// openAIReachabilityTransportErrorMarkers are substrings (matched case-insensitively
// against the raw transport error) that indicate a proxy/DNS/routing reachability fault.
// Matched signals are intentionally specific failure *reasons*, not the operation
// (e.g. we match "connection refused", not "proxyconnect") so that a transient
// failure of the same operation (a proxy timeout) is NOT misclassified as durable.
var openAIReachabilityTransportErrorMarkers = []string{
	"connection refused", // proxy/upstream endpoint down
	"no route to host",
	"network is unreachable",
	"no such host", // DNS resolution failure (bad/expired proxy hostname)
}

// classifyOpenAITransportError decides whether a transport-level upstream error
// is proxy credential rejection (10m cooldown), network/proxy reachability fault
// (30s cooldown), or a transient blip (retry first, then fail over while keeping
// the account schedulable).
func classifyOpenAITransportError(err error) openAITransportErrorClass {
	if err == nil {
		return openAITransportTransient
	}

	msg := strings.ToLower(err.Error())
	for _, marker := range openAIProxyAuthTransportErrorMarkers {
		if strings.Contains(msg, marker) {
			return openAITransportProxyAuth
		}
	}

	// — Typed reachability checks (preferred) —————————————————————————————————
	if errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.ENETUNREACH) {
		return openAITransportReachability
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return openAITransportReachability
	}

	// — String-marker fallback ————————————————————————————————————————————————
	for _, marker := range openAIReachabilityTransportErrorMarkers {
		if strings.Contains(msg, marker) {
			return openAITransportReachability
		}
	}
	return openAITransportTransient
}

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

// handleOpenAIUpstreamTransportError handles a transport-level upstream failure
// (Do/DoWithTLS returned a non-HTTP error: proxy/DNS/TCP/TLS). It:
//  1. records the failure in Ops error logs (status 0, kind=request_error);
//  2. for durable faults (expired/rejected proxy creds, dead proxy, DNS/routing)
//     temporarily unschedules the account (DB + in-memory) and logs a stable
//     warn event that alert rules can key on;
//  3. returns an error that is *UpstreamFailoverError (so the handler fails over
//     to a healthy account) for all non-canceled errors, or a plain error for
//     context.Canceled (client gone — no failover, no eviction).
//
// It deliberately does NOT write to the response: the handler owns the response
// (failover, or a protocol-correct error once failover is exhausted).
//
// passthrough tags the Ops error event for the OpenAI passthrough forward path.
// isClientCanceledTransportError reports a round-trip aborted because the client
// request context was canceled; it says nothing about upstream health.
func isClientCanceledTransportError(ctx context.Context, err error) bool {
	return errors.Is(err, context.Canceled) && ctx != nil && errors.Is(ctx.Err(), context.Canceled)
}

func (s *OpenAIGatewayService) handleOpenAIUpstreamTransportError(ctx context.Context, c *gin.Context, account *Account, err error, passthrough bool) error {
	if limited := openAIOAuthGatewayRateLimitFailover(err); limited != nil {
		return limited
	}
	if isDistillationGroupRequest(c, account) {
		return fmt.Errorf("upstream transport failed: %w", err)
	}
	if isClientCanceledTransportError(ctx, err) {
		return err
	}
	safeErr := sanitizeUpstreamErrorMessage(err.Error())
	if passthrough && isOpenAITransportRetryCandidate(ctx) && isOpenAITransportTimeout(err) && !IsOpenAIStreamResponseHeaderTimeout(err) {
		markOpenAITransportTimeoutPending(c)
	}
	setOpsUpstreamError(c, 0, safeErr, "")
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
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
		scheduleOllamaCloudUsageActivity(s.deferredService, account)
	}

	// A streaming response-header timeout is a soft scheduling signal. Keep the
	// account schedulable and let the bounded degradation state reduce only its
	// stream priority until a recovery response succeeds.
	if IsOpenAIStreamResponseHeaderTimeout(err) {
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
		s.BlockAccountScheduling(account, time.Now().Add(openAITransportTimeoutRuntimeCooldown), "transport_timeout")
	}

	class := classifyOpenAITransportError(err)
	// A pool-mode upstream (e.g. a restarting self-hosted cluster) recovers on
	// its own, so reachability failures only fail the attempt over. Rejected
	// proxy credentials are a local configuration fault and still cool down.
	if class == openAITransportReachability && account.IsPoolMode() {
		class = openAITransportTransient
	}
	if cooldown := class.CooldownDuration(); cooldown > 0 {
		s.tempUnscheduleOpenAITransportError(ctx, account, safeErr, cooldown)
	}

	return &UpstreamFailoverError{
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
func (s *OpenAIGatewayService) tempUnscheduleOpenAITransportError(ctx context.Context, account *Account, safeErr string, duration time.Duration) {
	if s == nil || account == nil || duration <= 0 {
		return
	}
	if s.cfg != nil && s.cfg.Gateway.DisableOpenAITransportErrorCooldown {
		return
	}
	if !globalTempUnschedulableEnabled(ctx, s.settingService) {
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

	bgCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), openAIAccountStateUpdateTimeout)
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
