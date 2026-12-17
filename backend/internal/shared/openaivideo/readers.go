package openaivideo

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type limitedReader struct {
	r           io.Reader
	limit       int64
	read        int64
	exceededErr error
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.limit <= 0 {
		if l.exceededErr != nil {
			return 0, l.exceededErr
		}
		return 0, fmt.Errorf("response exceeds %d bytes", l.limit)
	}
	maxRead := l.limit - l.read + 1
	if maxRead <= 0 {
		if l.exceededErr != nil {
			return 0, l.exceededErr
		}
		return 0, fmt.Errorf("response exceeds %d bytes", l.limit)
	}
	if int64(len(p)) > maxRead {
		p = p[:maxRead]
	}
	n, err := l.r.Read(p)
	if n > 0 {
		l.read += int64(n)
		if l.read > l.limit {
			if l.exceededErr != nil {
				return 0, l.exceededErr
			}
			return 0, fmt.Errorf("response exceeds %d bytes", l.limit)
		}
	}
	return n, err
}

// NewIdleTimeoutReader wraps body so that if no bytes are delivered within
// timeout, cancel is invoked and subsequent reads fail with ErrIdleTimeout.
func NewIdleTimeoutReader(body io.ReadCloser, timeout time.Duration, cancel context.CancelFunc) io.ReadCloser {
	if body == nil || timeout <= 0 {
		return body
	}
	r := &idleTimeoutReader{
		body:    body,
		timeout: timeout,
		cancel:  cancel,
	}
	r.lastActivity.Store(time.Now().UnixNano())
	r.mu.Lock()
	r.timer = time.AfterFunc(timeout, r.onTimer)
	r.mu.Unlock()
	return r
}

type idleTimeoutReader struct {
	body         io.ReadCloser
	timeout      time.Duration
	cancel       context.CancelFunc
	lastActivity atomic.Int64
	timedOut     atomic.Bool

	mu      sync.Mutex
	timer   *time.Timer
	stopped bool
}

func (r *idleTimeoutReader) onTimer() {
	if r.timedOut.Load() {
		return
	}
	elapsed := time.Since(time.Unix(0, r.lastActivity.Load()))
	if elapsed < r.timeout {
		rem := r.timeout - elapsed
		r.mu.Lock()
		if !r.stopped && r.timer != nil {
			r.timer.Reset(rem)
		}
		r.mu.Unlock()
		return
	}
	r.timedOut.Store(true)
	if r.cancel != nil {
		r.cancel()
	}
	_ = r.body.Close()
}

func (r *idleTimeoutReader) Read(p []byte) (int, error) {
	if r.timedOut.Load() {
		return 0, ErrIdleTimeout
	}
	n, err := r.body.Read(p)
	if n > 0 {
		r.lastActivity.Store(time.Now().UnixNano())
	}
	if err != nil && r.timedOut.Load() {
		return n, ErrIdleTimeout
	}
	return n, err
}

func (r *idleTimeoutReader) Close() error {
	r.mu.Lock()
	r.stopped = true
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	r.mu.Unlock()
	return r.body.Close()
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	payload, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(payload)) > limit {
		return payload[:limit], fmt.Errorf("response exceeds %d bytes", limit)
	}
	return payload, nil
}

func closeBody(resp *http.Response) {
	_ = resp.Body.Close()
}

func headerOr(header http.Header, name string) string {
	if value := header.Get(name); value != "" {
		return value
	}
	return "missing"
}

func errorBody(payload []byte) string {
	return truncate(strings.TrimSpace(string(payload)))
}

func truncate(s string) string {
	if len(s) > maxErrorBodyBytes {
		return s[:maxErrorBodyBytes] + "..."
	}
	return s
}
