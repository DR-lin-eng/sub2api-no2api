package testutil

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
)

var structuredLogCaptureMu sync.Mutex

type inMemoryLogSink struct {
	Mu     sync.Mutex         `json:"-" yaml:"-"`
	Events []*logger.LogEvent `json:"-" yaml:"-"`
}

func (s *inMemoryLogSink) WriteLogEvent(event *logger.LogEvent) {
	if event == nil {
		return
	}
	cloned := *event
	if event.Fields != nil {
		cloned.Fields = make(map[string]any, len(event.Fields))
		for k, v := range event.Fields {
			cloned.Fields[k] = v
		}
	}
	s.Mu.Lock()
	s.Events = append(s.Events, &cloned)
	s.Mu.Unlock()
}

func (s *inMemoryLogSink) ContainsMessage(substr string) bool {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, ev := range s.Events {
		if ev != nil && strings.Contains(ev.Message, substr) {
			return true
		}
	}
	return false
}

func (s *inMemoryLogSink) ContainsMessageAtLevel(substr, level string) bool {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	wantLevel := strings.ToLower(strings.TrimSpace(level))
	for _, ev := range s.Events {
		if ev == nil {
			continue
		}
		if strings.Contains(ev.Message, substr) && strings.ToLower(strings.TrimSpace(ev.Level)) == wantLevel {
			return true
		}
	}
	return false
}

func (s *inMemoryLogSink) ContainsFieldValue(field, substr string) bool {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, ev := range s.Events {
		if ev == nil || ev.Fields == nil {
			continue
		}
		if v, ok := ev.Fields[field]; ok && strings.Contains(fmt.Sprint(v), substr) {
			return true
		}
	}
	return false
}

func (s *inMemoryLogSink) ContainsField(field string) bool {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, ev := range s.Events {
		if ev == nil || ev.Fields == nil {
			continue
		}
		if _, ok := ev.Fields[field]; ok {
			return true
		}
	}
	return false
}

func CaptureStructuredLog(t *testing.T) (*inMemoryLogSink, func()) {
	t.Helper()
	structuredLogCaptureMu.Lock()

	err := logger.Init(logger.InitOptions{
		Level:       "debug",
		Format:      "json",
		ServiceName: "sub2api",
		Environment: "test",
		Output: logger.OutputOptions{
			ToStdout: true,
			ToFile:   false,
		},
		Sampling: logger.SamplingOptions{Enabled: false},
	})
	require.NoError(t, err)

	sink := &inMemoryLogSink{}
	logger.SetSink(sink)
	return sink, func() {
		logger.SetSink(nil)
		structuredLogCaptureMu.Unlock()
	}
}

type HttpUpstreamRecorder struct {
	LastReq      *http.Request   `json:"-" yaml:"-"`
	LastBody     []byte          `json:"-" yaml:"-"`
	LastProxyURL string          `json:"-" yaml:"-"`
	Requests     []*http.Request `json:"-" yaml:"-"`
	Bodies       [][]byte        `json:"-" yaml:"-"`
	AccountIDs   []int64         `json:"-" yaml:"-"`

	Resp      *http.Response   `json:"-" yaml:"-"`
	Responses []*http.Response `json:"-" yaml:"-"`
	Err       error            `json:"-" yaml:"-"`
	Errs      []error          `json:"-" yaml:"-"`
	OnDo      func()           `json:"-" yaml:"-"`
}

func (u *HttpUpstreamRecorder) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	u.LastReq = req
	u.LastProxyURL = proxyURL
	if req != nil && req.Body != nil {
		rawBody, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		body := rawBody
		if strings.EqualFold(strings.TrimSpace(req.Header.Get("Content-Encoding")), "zstd") {
			decoder, err := zstd.NewReader(nil)
			if err != nil {
				return nil, fmt.Errorf("create test zstd decoder: %w", err)
			}
			body, err = decoder.DecodeAll(rawBody, nil)
			decoder.Close()
			if err != nil {
				return nil, fmt.Errorf("decode test zstd request body: %w", err)
			}
		}

		// Expose the semantic body to existing assertions while preserving the
		// raw request and Content-Encoding for transport-level checks.
		u.LastBody = body
		u.Bodies = append(u.Bodies, append([]byte(nil), body...))
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(rawBody))
	}
	u.Requests = append(u.Requests, req)
	u.AccountIDs = append(u.AccountIDs, accountID)
	if u.OnDo != nil {
		u.OnDo()
	}
	if len(u.Errs) > 0 {
		err := u.Errs[0]
		u.Errs = u.Errs[1:]
		if err != nil {
			return nil, err
		}
	}
	if u.Err != nil {
		return nil, u.Err
	}
	if len(u.Responses) > 0 {
		resp := u.Responses[0]
		u.Responses = u.Responses[1:]
		return resp, nil
	}
	return u.Resp, nil
}

func (u *HttpUpstreamRecorder) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxyURL, accountID, accountConcurrency)
}
