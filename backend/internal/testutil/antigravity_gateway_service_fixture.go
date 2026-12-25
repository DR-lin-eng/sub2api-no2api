package testutil

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

type HttpUpstreamStub struct {
	Resp *http.Response `json:"-" yaml:"-"`
	Err  error          `json:"-" yaml:"-"`
}

func (s *HttpUpstreamStub) Do(_ *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return s.Resp, s.Err
}

func (s *HttpUpstreamStub) DoWithTLS(_ *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return s.Resp, s.Err
}

type QueuedHTTPUpstreamStub struct {
	Responses     []*http.Response                             `json:"-" yaml:"-"`
	Errors        []error                                      `json:"-" yaml:"-"`
	RequestBodies [][]byte                                     `json:"-" yaml:"-"`
	CallCount     int                                          `json:"-" yaml:"-"`
	OnCall        func(*http.Request, *QueuedHTTPUpstreamStub) `json:"-" yaml:"-"`
}

func (s *QueuedHTTPUpstreamStub) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	if req != nil && req.Body != nil {
		body, err := ReadUpstreamRequestBody(req)
		if err != nil {
			return nil, err
		}
		s.RequestBodies = append(s.RequestBodies, body)
	} else {
		s.RequestBodies = append(s.RequestBodies, nil)
	}

	idx := s.CallCount
	s.CallCount++
	if s.OnCall != nil {
		s.OnCall(req, s)
	}

	var resp *http.Response
	if idx < len(s.Responses) {
		resp = s.Responses[idx]
	}
	var err error
	if idx < len(s.Errors) {
		err = s.Errors[idx]
	}
	if resp == nil && err == nil {
		return nil, errors.New("unexpected upstream call")
	}
	return resp, err
}

func ReadUpstreamRequestBody(req *http.Request) ([]byte, error) {
	wire, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	req.Body = io.NopCloser(bytes.NewReader(wire))
	if req.Header.Get("Content-Encoding") != "gzip" {
		return wire, nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(wire))
	if err != nil {
		return nil, err
	}
	body, readErr := io.ReadAll(reader)
	if err := reader.Close(); readErr == nil {
		readErr = err
	}
	return body, readErr
}

func (s *QueuedHTTPUpstreamStub) DoWithTLS(req *http.Request, proxyURL string, accountID int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return s.Do(req, proxyURL, accountID, concurrency)
}

type AntigravitySettingRepoStub struct {
	Values map[string]string `json:"-" yaml:"-"`
}

func (s *AntigravitySettingRepoStub) Get(ctx context.Context, key string) (*domain.Setting, error) {
	panic("unexpected Get call")
}

func (s *AntigravitySettingRepoStub) GetValue(ctx context.Context, key string) (string, error) {
	if value, ok := s.Values[key]; ok {
		return value, nil
	}
	return "", domain.ErrSettingNotFound
}

func (s *AntigravitySettingRepoStub) Set(ctx context.Context, key, value string) error {
	panic("unexpected Set call")
}

func (s *AntigravitySettingRepoStub) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	panic("unexpected GetMultiple call")
}

func (s *AntigravitySettingRepoStub) SetMultiple(ctx context.Context, settings map[string]string) error {
	panic("unexpected SetMultiple call")
}

func (s *AntigravitySettingRepoStub) GetAll(ctx context.Context) (map[string]string, error) {
	panic("unexpected GetAll call")
}

func (s *AntigravitySettingRepoStub) Delete(ctx context.Context, key string) error {
	panic("unexpected Delete call")
}
