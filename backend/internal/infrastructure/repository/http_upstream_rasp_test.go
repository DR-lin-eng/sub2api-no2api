package repository

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/imroc/req/v3"
	"github.com/stretchr/testify/require"
)

func TestRASPUpstreamRedirectAndBody(t *testing.T) {
	before := rasp.Current()
	t.Cleanup(func() { rasp.Install(before) })
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "http://metadata.google.internal/?sensitive-value", http.StatusFound)
			return
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer server.Close()
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.AllowPrivateHosts = true
	guard := rasp.New(rasp.Block, true)
	rasp.Install(guard)
	upstream := NewHTTPUpstream(cfg, nil)
	redirect, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+"/redirect", nil)
	require.NoError(t, err)
	_, err = upstream.Do(redirect, "", 1, 1)
	require.ErrorIs(t, err, rasp.ErrBlocked)
	require.NotContains(t, err.Error(), "sensitive-value")
	require.EqualValues(t, 1, calls.Load())

	const data = `{"input":"SELECT 1; SELECT 2, http://localhost/"}`
	post, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+"/ok", strings.NewReader(data))
	require.NoError(t, err)
	resp, err := upstream.Do(post, "", 1, 1)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, data, string(body))
	require.EqualValues(t, 2, calls.Load())

	// RASP must not turn the existing independent private-host guard off.
	cfg.Security.URLAllowlist.AllowPrivateHosts = false
	for _, mode := range []rasp.Mode{rasp.Audit, rasp.Off} {
		rasp.Install(rasp.New(mode, false))
		_, err = NewHTTPUpstream(cfg, nil).Do(redirect, "", 1, 1)
		require.Error(t, err)
		require.NotErrorIs(t, err, rasp.ErrBlocked)
		require.EqualValues(t, 2, calls.Load())
	}
}

func TestRASPReqClientDirectAndProxy(t *testing.T) {
	before := rasp.Current()
	t.Cleanup(func() { rasp.Install(before) })
	rasp.Install(rasp.New(rasp.Block, false))
	var calls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer proxy.Close()
	direct := instrumentReqClient(req.C().SetTimeout(3 * time.Second).SetProxy(nil))
	defer direct.GetClient().CloseIdleConnections()
	require.NotNil(t, direct.GetTransport().DialContext)
	r, err := http.NewRequestWithContext(t.Context(), "GET", proxy.URL, nil)
	require.NoError(t, err)
	_, err = direct.GetClient().Do(r)
	require.ErrorIs(t, err, rasp.ErrBlocked)
	require.Zero(t, calls.Load())

	proxied := instrumentReqClient(req.C().SetTimeout(3 * time.Second).SetProxyURL(proxy.URL))
	defer proxied.GetClient().CloseIdleConnections()
	reqToProxy, err := http.NewRequestWithContext(t.Context(), "GET", "http://public.example/", nil)
	require.NoError(t, err)
	resp, err := proxied.GetClient().Do(reqToProxy)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.EqualValues(t, 1, calls.Load())
}

type raspTestBody struct {
	closed atomic.Int32
}

func (b *raspTestBody) Close() error             { b.closed.Add(1); return nil }
func (b *raspTestBody) Read([]byte) (int, error) { panic("a blocked request must not read the body") }

func TestRASPBlockedUploadsCloseBodyAndRedactURL(t *testing.T) {
	before := rasp.Current()
	t.Cleanup(func() { rasp.Install(before) })
	rasp.Install(rasp.New(rasp.Block, false))
	upstream := NewHTTPUpstream(&config.Config{}, nil)
	for _, public := range []bool{false, true} {
		ctx := t.Context()
		if public {
			ctx = accounttransport.WithHTTPUpstreamPublicUpload(ctx)
		}
		body := &raspTestBody{}
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, "https://127.0.0.1/fixture?sig=not-for-logs", body)
		require.NoError(t, err)
		req.ContentLength = 12
		_, err = upstream.Do(req, "", 1, 1)
		require.ErrorIs(t, err, rasp.ErrBlocked)
		require.NotContains(t, err.Error(), "not-for-logs")
		require.EqualValues(t, 1, body.closed.Load())
	}
}
