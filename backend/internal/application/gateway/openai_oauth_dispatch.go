package gateway

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"golang.org/x/sync/singleflight"
)

type openAIDispatchContextKey struct{}

var (
	errOpenAIExpiredBeforeDispatch  = fmt.Errorf("OpenAI request expired before dispatch: %w", context.DeadlineExceeded)
	errOpenAICanceledBeforeDispatch = fmt.Errorf("OpenAI request canceled before dispatch: %w", context.Canceled)
	errOpenAIPreparationAbandoned   = errors.New("OpenAI shared preparation caller stopped")
)

// The caller owns the dispatch deadline. Once the upstream accepts the
// request, the detached context must still allow draining the final usage.
// Never read this deadline from the client payload or forward it as a header.
func detachOpenAIUpstreamContext(ctx context.Context, account *domain.Account) (context.Context, context.CancelFunc) {
	upstream, release := detachUpstreamContext(ctx)
	if ctx != nil && ctx.Done() != nil && account != nil && account.IsOpenAIOAuth() {
		upstream = context.WithValue(upstream, openAIDispatchContextKey{}, ctx)
	}
	return upstream, release
}

func checkOpenAIDispatch(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	if parent, ok := ctx.Value(openAIDispatchContextKey{}).(context.Context); ok {
		if err := openAIDispatchStopped(parent); err != nil {
			return err
		}
	}
	return openAIDispatchStopped(ctx)
}

func openAIDispatchStopped(ctx context.Context) error {
	switch ctx.Err() {
	case context.Canceled:
		return errOpenAICanceledBeforeDispatch
	case context.DeadlineExceeded:
		return errOpenAIExpiredBeforeDispatch
	}
	// A deadline may have passed before the timer goroutine runs.
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return errOpenAIExpiredBeforeDispatch
	}
	return nil
}

// IsOpenAIDispatchStopped distinguishes a local abort from a network timeout.
func IsOpenAIDispatchStopped(err error) bool {
	return errors.Is(err, errOpenAIExpiredBeforeDispatch) || errors.Is(err, errOpenAICanceledBeforeDispatch)
}

// Share preparation results, never another caller's cancellation. A live
// waiter can take over abandoned work under its own deadline. Upstream
// failures (including a preparation timeout) are still shared normally.
func shareOpenAIPreparation(ctx context.Context, group *singleflight.Group, key string, prepare func() (any, error)) (any, error) {
	for {
		if stopped := checkOpenAIDispatch(ctx); stopped != nil {
			return nil, stopped
		}
		value, err, _ := group.Do(key, func() (any, error) {
			value, err := prepare()
			if (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) && checkOpenAIDispatch(ctx) != nil {
				return nil, errOpenAIPreparationAbandoned
			}
			return value, err
		})
		if stopped := checkOpenAIDispatch(ctx); stopped != nil {
			return nil, stopped
		}
		if !errors.Is(err, errOpenAIPreparationAbandoned) {
			return value, err
		}
	}
}

// openAIInferenceCredential keeps setup tokens confined to OpenAI inference.
// Never send them to token refresh, quota management or a shadow's parent.
func (s *OpenAIGatewayService) openAIInferenceCredential(ctx context.Context, account *domain.Account) (string, string, error) {
	if account != nil && account.Type == domain.AccountTypeSetupToken {
		if !account.IsOpenAI() || account.IsShadow() {
			return "", "", errors.New("unsupported setup-token inference account")
		}
		if err := checkOpenAIDispatch(ctx); err != nil {
			return "", "", err
		}
		token := account.GetOpenAIAccessToken()
		if strings.TrimSpace(token) == "" {
			return "", "", errors.New("access_token not found in credentials")
		}
		return token, "setup-token", nil
	}
	return s.GetAccessToken(ctx, account)
}
