package testutil

import (
	"io"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

type RecordingOKUpstream struct {
	Calls int `json:"-" yaml:"-"`
}

func (r *RecordingOKUpstream) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	r.Calls++
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader("ok")),
	}, nil
}

func (r *RecordingOKUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	return r.Do(req, proxyURL, accountID, accountConcurrency)
}
