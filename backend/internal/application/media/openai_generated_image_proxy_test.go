package media

import (
	"net/http"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

type generatedImageHTTPUpstreamStub struct {
	request           *http.Request
	proxyURL          string
	accountID         int64
	publicDestination bool
	resp              *http.Response
}

func (s *generatedImageHTTPUpstreamStub) Do(req *http.Request, proxyURL string, accountID int64, _ int) (*http.Response, error) {
	s.request = req
	s.proxyURL = proxyURL
	s.accountID = accountID
	s.publicDestination = accounttransport.HTTPUpstreamPublicDestination(req.Context())
	return s.resp, nil
}

func (s *generatedImageHTTPUpstreamStub) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return s.Do(req, proxyURL, accountID, accountConcurrency)
}
