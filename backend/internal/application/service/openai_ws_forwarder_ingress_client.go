package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	coderws "github.com/coder/websocket"
)

func (s *OpenAIGatewayService) openAIWSIngressInterTurnIdleTimeout() time.Duration {
	if s == nil || s.cfg == nil || s.cfg.Gateway.OpenAIWS.IngressInterTurnIdleTimeoutSeconds <= 0 {
		return 0
	}
	return time.Duration(s.cfg.Gateway.OpenAIWS.IngressInterTurnIdleTimeoutSeconds) * time.Second
}

func newOpenAIWSDownstreamWriteContext(
	controlCtx context.Context,
	hooks *OpenAIWSIngressHooks,
	timeout time.Duration,
) (context.Context, context.CancelFunc) {
	writeParent := controlCtx
	if hooks != nil && hooks.ClientLifecycleContext != nil {
		writeParent = hooks.ClientLifecycleContext
	}
	if writeParent == nil {
		writeParent = context.Background()
	}
	return context.WithTimeout(writeParent, timeout)
}

func skipFirstOpenAIWSBeforeTurnHook(hooks *OpenAIWSIngressHooks) *OpenAIWSIngressHooks {
	if hooks == nil || hooks.BeforeTurn == nil {
		return hooks
	}
	cloned := *hooks
	original := hooks.BeforeTurn
	cloned.BeforeTurn = func(turn int) error {
		if turn == 1 {
			return nil
		}
		return original(turn)
	}
	return &cloned
}

func (u *openAIWSIngressSession) writeClientMessage(message []byte) error {
	writeCtx, cancel := newOpenAIWSDownstreamWriteContext(u.ctx, u.hooks, u.service.openAIWSWriteTimeout())
	defer cancel()
	return u.clientConn.Write(writeCtx, coderws.MessageText, stripOpenAISafetyReviewDetails(message, ""))
}

func (u *openAIWSIngressSession) readClientMessage() ([]byte, error) {
	idleTimeout := u.service.openAIWSIngressInterTurnIdleTimeout()
	msgType, payload, readErr := ReadOpenAIWSClientMessage(
		u.ctx,
		u.clientConn,
		idleTimeout,
		coderws.StatusNormalClosure,
		"websocket idle timeout",
	)
	if readErr != nil {
		var closeErr *OpenAIWSClientCloseError
		if errors.As(readErr, &closeErr) && closeErr.StatusCode() == coderws.StatusNormalClosure {
			logOpenAIWSModeInfo("ingress_ws_inter_turn_idle_timeout account_id=%d timeout_seconds=%d", u.account.ID, int(idleTimeout.Seconds()))
		}
		return nil, readErr
	}
	if msgType != coderws.MessageText && msgType != coderws.MessageBinary {
		return nil, NewOpenAIWSClientCloseError(
			coderws.StatusPolicyViolation,
			fmt.Sprintf("unsupported websocket client message type: %s", msgType.String()),
			nil,
		)
	}
	return payload, nil
}
