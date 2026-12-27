package gateway

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/gin-gonic/gin"
	"net/http"
)

func (s *OpenAIGatewayService) newOpenAIStreamReadFailoverError(c *gin.Context, account *domain.Account, headers http.Header, requestID string, cause error, upstreamModel string) *domain.UpstreamFailoverError {
	code, message := classifyOpenAIUpstreamStreamReadError(cause)
	payload, _ := jsonx.Marshal(gin.H{"error": gin.H{"type": "upstream_error", "code": code, "message": message}})
	failover := s.newOpenAIStreamFailoverError(c, account, false, requestID, payload, message, headers)
	s.applyCompatStreamTerminalAccountError(c, account, payload, upstreamModel)
	failover.ResponseBody = payload
	failover.StreamReadErrorCode = code
	failover.ClientMessage = message
	return failover
}

func isOpenAIUpstreamStreamReadFailure(err error, contexts ...context.Context) bool {
	return !errors.Is(err, bufio.ErrTooLong) && shouldClassifyOpenAIUpstreamStreamReadError(err, contexts...)
}

// recordOpenAIStreamReadErrorAfterOutput records the upstream failure after
// downstream output has committed. It does not write another client event.
func (s *OpenAIGatewayService) recordOpenAIStreamReadErrorAfterOutput(c *gin.Context, account *domain.Account, passthrough bool, requestID string, err error) {
	var requestContext context.Context
	if c != nil && c.Request != nil {
		requestContext = c.Request.Context()
	}
	if !isOpenAIUpstreamStreamReadFailure(err, requestContext) {
		return
	}
	s.recordOpenAIStreamUpstreamError(c, account, passthrough, requestID,
		openAIStreamFailedAfterOutputKind, nil, "OpenAI stream disconnected before completion: "+err.Error())
}

const (
	// OpenAIUpstreamHTTP2StreamErrorCode is returned to OpenAI-compatible clients
	// when an upstream HTTP/2 response stream is reset after the request started.
	OpenAIUpstreamHTTP2StreamErrorCode = "upstream_http2_stream_error"
	OpenAIUpstreamStreamReadErrorCode  = "upstream_stream_read_error"
	OpenAIUpstreamStreamTruncatedCode  = "upstream_stream_truncated"
)

var ErrOpenAIUpstreamStreamTruncated = errors.New("upstream stream ended before any terminal chunk")

type openAIUpstreamStreamReadError struct {
	cause         error
	clientCode    string
	clientMessage string
}

func (e *openAIUpstreamStreamReadError) Error() string {
	return fmt.Sprintf("stream usage incomplete: %v", e.cause)
}

func (e *openAIUpstreamStreamReadError) Unwrap() error { return e.cause }

func newOpenAIUpstreamStreamReadError(err error) error {
	code, message := classifyOpenAIUpstreamStreamReadError(err)
	return &openAIUpstreamStreamReadError{
		cause:         err,
		clientCode:    code,
		clientMessage: message,
	}
}

// shouldClassifyOpenAIUpstreamStreamReadError excludes local cancellation and
// response-size enforcement from upstream transport retry classification.
func shouldClassifyOpenAIUpstreamStreamReadError(err error, contexts ...context.Context) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, gatewayprotocol.ErrUpstreamResponseBodyTooLarge) {
		return false
	}
	for _, ctx := range contexts {
		if ctx != nil && ctx.Err() != nil {
			return false
		}
	}
	return true
}

// OpenAIUpstreamStreamReadErrorDetails returns the stable, sanitized client
// classification attached to an upstream stream read failure.
func OpenAIUpstreamStreamReadErrorDetails(err error) (code, message string, ok bool) {
	var streamErr *openAIUpstreamStreamReadError
	if !errors.As(err, &streamErr) || streamErr == nil {
		return "", "", false
	}
	return streamErr.clientCode, streamErr.clientMessage, true
}

func classifyOpenAIUpstreamStreamReadError(err error) (code, message string) {
	if err != nil {
		if errors.Is(err, ErrOpenAIUpstreamStreamTruncated) {
			return OpenAIUpstreamStreamTruncatedCode, "Upstream response stream ended before completion"
		}
		lower := strings.ToLower(err.Error())
		// net/http's HTTP/2 stream error is unexported. Its stable text contains
		// "stream error: stream ID ..."; match only the transport signature and
		// never pass the original text to the client.
		if strings.Contains(lower, "stream error: stream id ") ||
			(strings.Contains(lower, "http2:") && strings.Contains(lower, "stream")) {
			return OpenAIUpstreamHTTP2StreamErrorCode, "Upstream HTTP/2 stream failed"
		}
	}
	return OpenAIUpstreamStreamReadErrorCode, "Upstream response stream was interrupted"
}
