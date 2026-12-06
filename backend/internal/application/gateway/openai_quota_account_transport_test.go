package gateway

import (
	"io"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

type quotaAccountTransportCapture struct {
	request      *http.Request
	profile      *tlsfingerprint.Profile
	requestBody  string
	responseBody string
	responseCode int
}

func (c *quotaAccountTransportCapture) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	return c.DoWithTLS(req, proxyURL, accountID, accountConcurrency, nil)
}

func (c *quotaAccountTransportCapture) DoWithTLS(req *http.Request, _ string, _ int64, _ int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	c.request = req
	c.profile = profile
	if req != nil && req.Body != nil {
		body, _ := io.ReadAll(req.Body)
		c.requestBody = string(body)
	}
	status := c.responseCode
	if status == 0 {
		status = http.StatusOK
	}
	body := c.responseBody
	if body == "" {
		body = `{"ok":true}`
	}
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}
