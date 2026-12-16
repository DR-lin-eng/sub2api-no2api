package openaiws

import (
	"context"
	"errors"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/requestmodel"
	coderws "github.com/coder/websocket"
)

type openAIWSClientReadResult struct {
	messageType coderws.MessageType
	payload     []byte
	err         error
	release     func()
}

type openAIWSClientReaderKey struct{}

type openAIWSClientReader struct {
	conn    *coderws.Conn
	results chan openAIWSClientReadResult
	ended   context.Context
	stop    context.CancelFunc
	done    chan struct{}
}

// WatchOpenAIWSClient runs one reader for the connection, including while a turn
// waits for admission. Reading ahead stops at one pending message.
func WatchOpenAIWSClient(ctx context.Context, conn *coderws.Conn) (context.Context, func()) {
	readCtx, stop := context.WithCancel(ctx)
	ended, end := context.WithCancelCause(context.Background())
	reader := &openAIWSClientReader{
		conn: conn, results: make(chan openAIWSClientReadResult), ended: ended,
		stop: stop, done: make(chan struct{}),
	}
	go func() {
		defer close(reader.done)
		defer end(nil)
		for readCtx.Err() == nil {
			messageType, payload, err := conn.Read(context.Background())
			if err != nil {
				end(err)
				return
			}
			payloadBytes := int64(len(payload))
			if payloadBytes == 0 {
				payloadBytes = 1
			}
			release, ok := AcquireOpenAIWSMessageBudget(payloadBytes)
			if !ok {
				end(errors.New("openai websocket process memory budget exceeded"))
				return
			}
			select {
			case reader.results <- openAIWSClientReadResult{messageType: messageType, payload: payload, release: release}:
			case <-readCtx.Done():
				release()
				return
			}
		}
	}()
	return context.WithValue(ctx, openAIWSClientReaderKey{}, reader), func() {
		stop()
		_ = conn.CloseNow()
		<-reader.done
	}
}

// OpenAIWSClientAdmissionContext cancels a queued turn when the peer closes.
// The forwarding context remains available for draining upstream usage.
func OpenAIWSClientAdmissionContext(ctx context.Context) (context.Context, func()) {
	reader, _ := ctx.Value(openAIWSClientReaderKey{}).(*openAIWSClientReader)
	waitCtx, cancel := context.WithCancelCause(ctx)
	if reader == nil {
		return waitCtx, func() { cancel(nil) }
	}
	stopCallback := context.AfterFunc(reader.ended, func() { cancel(context.Cause(reader.ended)) })
	if reader.ended.Err() != nil {
		cancel(context.Cause(reader.ended))
	}
	return waitCtx, func() {
		stopCallback()
		cancel(nil)
	}
}

// ReadOpenAIWSClientMessage keeps one reader alive while control events send
// their close frame, then closes the transport and joins that reader.
func ReadOpenAIWSClientMessage(
	controlCtx context.Context,
	conn *coderws.Conn,
	timeout time.Duration,
	timeoutStatus coderws.StatusCode,
	timeoutReason string,
) (coderws.MessageType, []byte, error) {
	return ReadOpenAIWSClientMessageWithTimeoutStart(
		controlCtx,
		conn,
		timeout,
		timeoutStatus,
		timeoutReason,
		nil,
		nil,
	)
}

// readOpenAIWSClientMessageWithTimeoutStart supports readers whose timeout
// starts after a state transition, such as a completed passthrough turn. When
// timeoutActive is nil, a positive timeout starts immediately.
func ReadOpenAIWSClientMessageWithTimeoutStart(
	controlCtx context.Context,
	conn *coderws.Conn,
	timeout time.Duration,
	timeoutStatus coderws.StatusCode,
	timeoutReason string,
	timeoutStart <-chan struct{},
	timeoutActive func() bool,
) (coderws.MessageType, []byte, error) {
	return ReadOpenAIWSClientMessageForAttempt(controlCtx, nil, conn, timeout, timeoutStatus, timeoutReason, timeoutStart, timeoutActive)
}

// ReadOpenAIWSClientMessageForAttempt lets a rejected upstream detach its
// consumer without closing the shared client reader needed by the next attempt.
func ReadOpenAIWSClientMessageForAttempt(
	controlCtx context.Context, attemptDone <-chan struct{}, conn *coderws.Conn,
	timeout time.Duration, timeoutStatus coderws.StatusCode, timeoutReason string,
	timeoutStart <-chan struct{}, timeoutActive func() bool,
) (coderws.MessageType, []byte, error) {
	if conn == nil {
		return 0, nil, errors.New("openai websocket client connection is nil")
	}
	if controlCtx == nil {
		controlCtx = context.Background()
	}

	reader, _ := controlCtx.Value(openAIWSClientReaderKey{}).(*openAIWSClientReader)
	var readDone <-chan openAIWSClientReadResult
	var readerEnded <-chan struct{}
	if reader != nil && reader.conn == conn {
		readDone = reader.results
		readerEnded = reader.ended.Done()
	} else {
		reader = nil
		attemptDone = nil // A standalone socket read must be joined on close.
		result := make(chan openAIWSClientReadResult, 1)
		readDone = result
		go func() {
			messageType, payload, err := conn.Read(context.Background())
			if err != nil {
				result <- openAIWSClientReadResult{messageType: messageType, payload: payload, err: err}
				return
			}
			payloadBytes := int64(len(payload))
			if payloadBytes == 0 {
				payloadBytes = 1
			}
			release, ok := AcquireOpenAIWSMessageBudget(payloadBytes)
			if !ok {
				result <- openAIWSClientReadResult{messageType: messageType, err: errors.New("openai websocket process memory budget exceeded")}
				return
			}
			result <- openAIWSClientReadResult{messageType: messageType, payload: payload, release: release}
		}()
	}

	var timer *time.Timer
	var timeoutCh <-chan time.Time
	startTimeout := func() {
		if timeout <= 0 || (timeoutActive != nil && !timeoutActive()) {
			return
		}
		if timer == nil {
			timer = time.NewTimer(timeout)
		} else {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(timeout)
		}
		timeoutCh = timer.C
	}
	if timeoutActive == nil || timeoutActive() {
		startTimeout()
	}
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	closeAndJoin := func(status coderws.StatusCode, reason string, cause error) (coderws.MessageType, []byte, error) {
		if reader != nil {
			reader.stop()
		}
		_ = conn.Close(status, reason)
		_ = conn.CloseNow()
		if reader != nil {
			<-reader.done
		} else {
			<-readDone
		}
		return 0, nil, NewOpenAIWSClientCloseError(status, reason, cause)
	}

	for {
		select {
		case result := <-readDone:
			if result.release != nil {
				defer result.release()
			}
			if result.err == nil {
				if err := requestmodel.ValidateJSONModelFields(result.payload); err != nil {
					_ = conn.Close(coderws.StatusPolicyViolation, err.Error())
					return result.messageType, nil, NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, err.Error(), err)
				}
			}
			return result.messageType, result.payload, result.err
		case <-readerEnded:
			return 0, nil, context.Cause(reader.ended)
		case <-attemptDone:
			if controlCtx.Err() == nil {
				return 0, nil, context.Canceled
			}
			attemptDone = nil
		case <-timeoutStart:
			startTimeout()
		case <-timeoutCh:
			return closeAndJoin(timeoutStatus, timeoutReason, context.DeadlineExceeded)
		case <-controlCtx.Done():
			cause := context.Cause(controlCtx)
			if errors.Is(cause, domain.ErrOpenAIWSIngressLeaseLost) {
				return closeAndJoin(
					coderws.StatusTryAgainLater,
					"websocket ingress capacity lease lost; please reconnect",
					cause,
				)
			}
			return closeAndJoin(coderws.StatusGoingAway, "websocket request canceled", cause)
		}
	}
}
