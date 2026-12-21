package openaivideo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

type mcpSession struct {
	remote         Remote
	sessionID      string
	protocol       string
	isToolsList    bool
	toolReadLimit  int64
	workingLease   *WorkingLease
	headerTimeout  time.Duration
	idleReadTimout time.Duration
}

func (s *mcpSession) initialize(ctx context.Context) error {
	initDoc := newStringDoc(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"capabilities":{}}}`)
	if err := setAll(initDoc,
		"params.protocolVersion", mcpProtocolVersion,
		"params.clientInfo.name", mcpClientName,
		"params.clientInfo.title", "Codex",
		"params.clientInfo.version", mcpClientVersion,
	); err != nil {
		return err
	}
	result, err := s.request(ctx, initDoc.Bytes(), "0")
	if err != nil {
		return err
	}
	s.protocol = gjson.GetBytes(result, "protocolVersion").String()
	if s.protocol == "" {
		return errors.New("openaivideo: MCP initialize response has no protocolVersion")
	}
	_, err = s.post(ctx, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`), "")
	return err
}

func (s *mcpSession) request(ctx context.Context, body []byte, id string) ([]byte, error) {
	message, err := s.post(ctx, body, id)
	if err != nil {
		return nil, err
	}
	if message == nil {
		return nil, errors.New("openaivideo: MCP server accepted a request without a response")
	}
	if rpcErr := jsonview.ParseRaw(message).Get("error"); rpcErr.Exists() {
		code, msg := rpcErr.Get("code").Int(), rpcErr.Get("message").String()
		if (id == "1" || (s.isToolsList && id != "0")) && isUnknownVideoToolRPCError(code, msg, rpcErr.Get("data")) {
			return nil, ErrVideoToolUnsupported
		}
		return nil, mcpRPCError{code: code, msg: truncate(msg)}
	}
	result := jsonview.ParseRaw(message).Get("result")
	if !result.Exists() {
		return nil, errors.New("openaivideo: MCP response has no result")
	}
	return rawJSONBytesNoCopy(result.Raw), nil
}

func rawJSONBytesNoCopy(raw string) []byte {
	if len(raw) == 0 {
		return nil
	}
	return unsafe.Slice(unsafe.StringData(raw), len(raw))
}

func (s *mcpSession) post(ctx context.Context, body []byte, id string) ([]byte, error) {
	reqCtx, cancelReq := context.WithCancel(ctx)
	defer cancelReq()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, mcpURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("openaivideo: build MCP request: %w", err)
	}
	s.setHeaders(req)
	req.Header.Set("Accept", "text/event-stream, application/json")
	req.Header.Set("Content-Type", "application/json")
	var headerTimedOut atomic.Bool
	var headerTimer *time.Timer
	if s.headerTimeout > 0 {
		headerTimer = time.AfterFunc(s.headerTimeout, func() {
			headerTimedOut.Store(true)
			cancelReq()
		})
	}
	resp, err := s.remote.Do(req)
	if headerTimer != nil {
		headerTimer.Stop()
	}
	if err != nil {
		if headerTimedOut.Load() && ctx.Err() == nil {
			return nil, ErrIdleTimeout
		}
		return nil, fmt.Errorf("openaivideo: MCP request: %w", err)
	}
	idleBody := NewIdleTimeoutReader(resp.Body, s.idleReadTimout, cancelReq)
	defer func() { _ = idleBody.Close() }()
	if session := resp.Header.Get("Mcp-Session-Id"); session != "" && s.sessionID == "" {
		s.sessionID = session
	}
	if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode > 299 {
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusTooManyRequests {
			if s.isToolsList {
				body, _ := readLimited(idleBody, maxErrorBodyBytes)
				return nil, NewPreUploadStatusError(resp.StatusCode, resp.Header, body)
			}
			return nil, NewPostUploadStatusError(resp.StatusCode)
		}
		payload, _ := readLimited(idleBody, maxErrorBodyBytes)
		if resp.StatusCode == http.StatusNotFound && s.sessionID != "" && !s.isToolsList {
			return nil, errors.New("openaivideo: MCP session expired with 404 Not Found")
		}
		return nil, mcpHTTPStatusError{code: resp.StatusCode, body: errorBody(payload)}
	}
	if id == "" {
		_, _ = io.Copy(io.Discard, io.LimitReader(idleBody, maxErrorBodyBytes))
		return nil, nil
	}
	readLimit := int64(maxJSONResponseBytes)
	var limitExceededErr error
	var lease *WorkingLease
	if s.isToolsList {
		lease = s.workingLease
		if id != "0" {
			readLimit = maxToolsListResponseBytes
		}
	} else if id == "1" {
		readLimit = s.toolReadLimit
		if readLimit <= 0 || readLimit > maxMCPResponseBytes {
			readLimit = DefaultMaxTurnFrameBytes + mcpEnvelopeOverheadBytes
		}
		limitExceededErr = NewFrameBudgetExceededError()
		lease = s.workingLease
	}
	limitedBody := &limitedReader{
		r:           idleBody,
		limit:       readLimit,
		exceededErr: limitExceededErr,
	}
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	switch mediaType {
	case "text/event-stream":
		return readEventStream(limitedBody, id, int(min(readLimit+1024, maxMCPResponseBytes)), lease)
	case "application/json":
		payload, errRead := readAllWithWorkingLease(limitedBody, readLimit, lease)
		if errRead != nil {
			if errors.Is(errRead, ErrIdleTimeout) {
				return nil, errRead
			}
			if _, ok := errors.AsType[TurnError](errRead); ok {
				return nil, errRead
			}
			if _, ok := errors.AsType[MemoryLimitError](errRead); ok {
				return nil, errRead
			}
			return nil, fmt.Errorf("openaivideo: read MCP response: %w", errRead)
		}
		if !isResponseFor(payload, id) {
			return nil, errors.New("openaivideo: MCP response id does not match the request")
		}
		return payload, nil
	default:
		return nil, fmt.Errorf("openaivideo: unexpected MCP response content type %q", mediaType)
	}
}

func (s *mcpSession) setHeaders(req *http.Request) {
	s.remote.setAuthHeaders(req)
	req.Header.Set("X-OpenAI-Product-Sku", productSKU)
	req.Header.Set("originator", originator)
	if s.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", s.sessionID)
	}
	if s.protocol != "" {
		req.Header.Set("MCP-Protocol-Version", s.protocol)
	}
}

func (s *mcpSession) close(ctx context.Context) {
	if s.sessionID == "" {
		return
	}
	baseCtx := context.Background()
	if ctx != nil {
		baseCtx = context.WithoutCancel(ctx)
	}
	closeCtx, cancel := withStageTimeout(baseCtx, mcpCloseTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(closeCtx, http.MethodDelete, mcpURL, nil)
	if err != nil {
		return
	}
	s.setHeaders(req)
	resp, err := s.remote.Do(req)
	if err != nil {
		return
	}
	stopCloseOnDeadline := context.AfterFunc(closeCtx, func() {
		_ = resp.Body.Close()
	})
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBodyBytes))
	stopCloseOnDeadline()
	closeBody(resp)
}
