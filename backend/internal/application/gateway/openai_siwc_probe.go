package gateway

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/httpbody"
)

func PrepareOpenAISIWCProbe(req *http.Request, account *domain.Account) error {
	if req == nil || !account.IsOpenAISIWC() {
		return nil
	}
	ApplyOpenAISIWCHeaders(req.Header)
	if req.Method != http.MethodPost || req.Body == nil || !strings.Contains(req.URL.Path, "/responses") {
		return nil
	}
	// Only internally generated account probes pass here. This is a request, not a streamed response.
	body, err := httpbody.ReadAllLimited(req.Body, 8<<20)
	_ = req.Body.Close()
	if err != nil {
		return err
	}
	body, err = normalizeOpenAISIWCBody(body, strings.HasSuffix(req.URL.Path, "/compact"), false)
	if err != nil {
		return err
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.ContentLength = int64(len(body))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	return nil
}
