package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/tidwall/gjson"
)

var (
	processCodexProbeBudget  codexProbeBudget
	errCodexProbeRateLimited = errors.New("automatic probe rate limited")
	errCodexProbeBackoff     = errors.New("automatic probes cooling down")
)

// This budget counts actual attempts, independently of target churn, proxy
// selection and the monitoring switch. Existing attempts retain their slots
// until the transport finishes, even when the window shrinks.
type codexProbeBudget struct {
	mu             sync.Mutex
	active         int
	window         int // zero uses the configured ceiling
	consecutive429 int
	cooldownUntil  time.Time
	nextIncrease   time.Time
	changed        chan struct{}
}

func (b *codexProbeBudget) coolingDown() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return time.Now().Before(b.cooldownUntil)
}

func (b *codexProbeBudget) limit(ceiling int) int {
	if b.window == 0 {
		return ceiling
	}
	return min(ceiling, b.window)
}

func (b *codexProbeBudget) acquire(ctx context.Context, ceiling int) error {
	for {
		b.mu.Lock()
		if err := ctx.Err(); err != nil {
			b.mu.Unlock()
			return err
		}
		if time.Now().Before(b.cooldownUntil) {
			b.mu.Unlock()
			return errCodexProbeBackoff
		}
		if b.active < b.limit(ceiling) {
			b.active++
			b.mu.Unlock()
			return nil
		}
		if b.changed == nil {
			b.changed = make(chan struct{})
		}
		changed := b.changed
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}

func (b *codexProbeBudget) release(ceiling int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.active--
	now := time.Now()
	// Ignore the tail of a burst during backoff, and sibling cancellations
	// after the first successful probe. Neither represents fresh feedback.
	if !now.Before(b.cooldownUntil) && !errors.Is(err, context.Canceled) {
		if errors.Is(err, errCodexProbeRateLimited) {
			b.consecutive429++
			if b.consecutive429 >= 2 {
				b.window = max(1, b.limit(ceiling)/2)
				b.consecutive429 = 0
				b.cooldownUntil = now.Add(openAICodexAutoProbeRetryInterval)
				b.nextIncrease = b.cooldownUntil.Add(openAICodexAutoProbeRetryInterval)
			}
		} else {
			b.consecutive429 = 0
			if err == nil && b.window > 0 && !now.Before(b.nextIncrease) {
				b.window += max(1, b.window/4)
				if b.window >= ceiling {
					b.window = 0
				}
				b.nextIncrease = now.Add(openAICodexAutoProbeRetryInterval)
			}
		}
	}
	if b.changed != nil {
		close(b.changed)
		b.changed = nil
	}
}

func (s *OpenAIGatewayService) runCodexProbeAttempt(ctx context.Context, account *domain.Account, model string, usesHTTP bool, proxy *domain.Proxy) (state string, err error) {
	ceiling := config.DefaultCodexProbeConcurrency
	if s.cfg != nil && s.cfg.Gateway.CodexSimulation.ProbeConcurrency > 0 {
		ceiling = min(config.MaxCodexProbeConcurrency, s.cfg.Gateway.CodexSimulation.ProbeConcurrency)
	}
	// Waiting for capacity is part of the existing attempt deadline.
	ctx, cancel := context.WithTimeout(ctx, openAICodexAutoProbeAttemptTimeout)
	defer cancel()
	if err = processCodexProbeBudget.acquire(ctx, ceiling); err != nil {
		return "", err
	}
	defer func() { processCodexProbeBudget.release(ceiling, err) }()
	if proxy != nil {
		if usesHTTP {
			return s.probeOpenAICodexTurnStateViaHTTPProxy(ctx, account, model, proxy)
		}
		return s.probeOpenAICodexTurnStateViaProxy(ctx, account, model, proxy)
	}
	if usesHTTP {
		return s.probeOpenAICodexTurnStateViaHTTP(ctx, account, model)
	}
	return s.probeOpenAICodexTurnStateViaAccountRoute(ctx, account, model)
}

func codexProbeStatusError(status int, err error) error {
	if status == http.StatusTooManyRequests {
		return fmt.Errorf("%w: %w", errCodexProbeRateLimited, err)
	}
	return err
}

func codexProbeEventError(message []byte, err error) error {
	status := openaiws.OpenAIWSPayloadStatusCode(message)
	if status == 0 {
		status = int(gjson.GetBytes(message, "status").Int())
	}
	if status == 0 {
		status = int(gjson.GetBytes(message, "status_code").Int())
	}
	return codexProbeStatusError(status, err)
}
