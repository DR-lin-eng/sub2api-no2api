package gateway

import (
	"errors"
	"fmt"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	coderws "github.com/coder/websocket"
)

func (s *OpenAIGatewayService) openAIWSIngressInterTurnIdleTimeout() time.Duration {
	if s == nil || s.cfg == nil || s.cfg.Gateway.OpenAIWS.IngressInterTurnIdleTimeoutSeconds <= 0 {
		return 0
	}
	return time.Duration(s.cfg.Gateway.OpenAIWS.IngressInterTurnIdleTimeoutSeconds) * time.Second
}

func (u *openAIWSIngressSession) writeClientMessage(message []byte) error {
	writeCtx, cancel := openaiws.NewOpenAIWSDownstreamWriteContext(u.ctx, u.hooks, u.service.openAIWSWriteTimeout())
	defer cancel()
	return u.clientConn.Write(writeCtx, coderws.MessageText, StripOpenAISafetyReviewDetails(message, ""))
}

func (u *openAIWSIngressSession) readClientMessage() ([]byte, error) {
	idleTimeout := u.service.openAIWSIngressInterTurnIdleTimeout()
	msgType, payload, readErr := openaiws.ReadOpenAIWSClientMessage(
		u.ctx,
		u.clientConn,
		idleTimeout,
		coderws.StatusNormalClosure,
		"websocket idle timeout",
	)
	if readErr != nil {
		var closeErr *openaiws.OpenAIWSClientCloseError
		if errors.As(readErr, &closeErr) && closeErr.StatusCode() == coderws.StatusNormalClosure {
			openaiws.LogOpenAIWSModeInfo("ingress_ws_inter_turn_idle_timeout account_id=%d timeout_seconds=%d", u.account.ID, int(idleTimeout.Seconds()))
		}
		return nil, readErr
	}
	if msgType != coderws.MessageText && msgType != coderws.MessageBinary {
		return nil, openaiws.NewOpenAIWSClientCloseError(
			coderws.StatusPolicyViolation,
			fmt.Sprintf("unsupported websocket client message type: %s", msgType.String()),
			nil,
		)
	}
	return payload, nil
}
