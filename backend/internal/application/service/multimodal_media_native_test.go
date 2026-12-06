//go:build unit

package service

import (
	"net/http"
)

type mediaProtocolHTTP struct {
	HTTPUpstream
	client *http.Client
}

func (u mediaProtocolHTTP) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.client.Do(req)
}
