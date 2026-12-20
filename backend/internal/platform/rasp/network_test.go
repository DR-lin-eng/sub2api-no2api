package rasp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNetworkPolicy(t *testing.T) {
	for _, tc := range []struct {
		target        string
		want, private rule
	}{
		{"https://api.example.org/v1/chat/completions", noMatch, noMatch},
		{"wss://api.example.org/v1/responses", noMatch, noMatch},
		{"http://8.8.8.8", noMatch, noMatch},
		{"https://[2606:4700:4700::1111]", noMatch, noMatch},
		{"https://LOCALHOST./", networkNonPublic, noMatch},
		{"http://app.localhost:80", networkNonPublic, noMatch},
		{"http://127.0.0.1:80", networkNonPublic, noMatch},
		{"https://10.20.0.1", networkNonPublic, noMatch},
		{"https://[::ffff:192.168.0.5]", networkNonPublic, noMatch},
		{"https://[fd00::1]", networkNonPublic, noMatch},
		{"https://[::]", networkNonPublic, networkNonPublic},
		{"http://[::ffff:169.254.169.254]", networkMetadata, networkMetadata},
		{"http://169.254.169.254", networkMetadata, networkMetadata},
		{"http://[fd00:ec2::254]", networkMetadata, networkMetadata},
		{"http://100.100.100.200", networkMetadata, networkMetadata},
		{"http://metadata.GOOGLE.internal.", networkMetadata, networkMetadata},
		{"https://name:opaque@example.org", networkURL, networkURL},
		{"file:///ignored", networkURL, networkURL},
	} {
		u, err := url.Parse(tc.target)
		require.NoError(t, err)
		for _, allowPrivate := range []bool{false, true} {
			want := tc.want
			if allowPrivate {
				want = tc.private
			}
			g := New(Block, allowPrivate)
			err := g.CheckURL(t.Context(), u)
			if want == noMatch {
				require.NoError(t, err, tc.target)
			} else {
				require.ErrorIs(t, err, ErrBlocked, tc.target)
				require.EqualValues(t, 1, g.rules[want].hits.Load(), tc.target)
			}
			require.NoError(t, New(Audit, allowPrivate).CheckURL(t.Context(), u))
			require.NoError(t, New(Off, allowPrivate).CheckURL(t.Context(), u))
		}
	}
}

func TestDialerChecksResolvedSocketAndPreservesControl(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	for _, mode := range []Mode{Off, Audit, Block} {
		called := false
		dialer := &net.Dialer{Timeout: 2 * time.Second, Control: func(_, _ string, _ syscall.RawConn) error {
			called = true
			return nil
		}}
		g := New(mode, false)
		g.ProtectDialer(dialer)
		_, port, err := net.SplitHostPort(listener.Addr().String())
		require.NoError(t, err)
		conn, err := dialer.DialContext(t.Context(), "tcp4", net.JoinHostPort("localhost", port))
		if mode == Block {
			require.ErrorIs(t, err, ErrBlocked)
			require.False(t, called)
			require.Nil(t, conn)
		} else {
			require.NoError(t, err)
			require.True(t, called)
			require.NoError(t, conn.Close())
		}
	}
	sentinel := errors.New("existing socket policy")
	d := &net.Dialer{ControlContext: func(context.Context, string, string, syscall.RawConn) error { return sentinel }}
	New(Block, true).ProtectDialer(d)
	require.ErrorIs(t, d.ControlContext(t.Context(), "tcp4", "127.0.0.1:1234", nil), sentinel)
}

type transportProbe struct {
	calls, closed int
}

func (p *transportProbe) RoundTrip(req *http.Request) (*http.Response, error) {
	p.calls++
	return &http.Response{
		StatusCode: http.StatusFound, Request: req, Body: http.NoBody,
		Header: http.Header{"Location": []string{"http://127.0.0.1/"}},
	}, nil
}

func (p *transportProbe) CloseIdleConnections() { p.closed++ }

type bodyProbe struct{ closed bool }

func (p *bodyProbe) Read([]byte) (int, error) { panic("must not inspect content") }
func (p *bodyProbe) Close() error             { p.closed = true; return nil }

func TestTransportRechecksRedirectsAndClosesBody(t *testing.T) {
	probe := &transportProbe{}
	g := New(Block, false)
	client := &http.Client{Transport: g.WrapTransport(probe)}
	req := httptest.NewRequest("GET", "https://example.org", nil)
	req.RequestURI = ""
	_, err := client.Do(req)
	require.ErrorIs(t, err, ErrBlocked)
	require.Equal(t, 1, probe.calls)
	client.CloseIdleConnections()
	require.Equal(t, 1, probe.closed)
	body := &bodyProbe{}
	blocked := httptest.NewRequest("POST", "http://localhost/", body)
	_, err = client.Transport.RoundTrip(blocked)
	require.ErrorIs(t, err, ErrBlocked)
	require.True(t, body.closed)
	require.Equal(t, 1, probe.calls)
}

func TestTransportPreservesStreamAndContent(t *testing.T) {
	const prompt = "SELECT 1; SELECT 2\nhttp://localhost/\n../guide.md"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write(append([]byte("data: "), data...))
		_ = http.NewResponseController(w).Flush()
		_, _ = w.Write([]byte("\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()
	client := &http.Client{Transport: New(Block, true).WrapTransport(server.Client().Transport), Timeout: 2 * time.Second}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, strings.NewReader(prompt))
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "data: "+prompt+"\n\ndata: [DONE]\n\n", string(data))
}

func TestTrustedProxyIsNotTheTarget(t *testing.T) {
	var contacted atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contacted.Add(1)
		if r.URL.Host != "allowed.example" {
			t.Error("unexpected destination")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer proxy.Close()
	proxyURL, err := url.Parse(proxy.URL)
	require.NoError(t, err)
	g := New(Block, false)
	d := &net.Dialer{Timeout: time.Second}
	g.ProtectDialer(d)
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL), DialContext: d.DialContext}
	client := &http.Client{Transport: g.WrapProxyTransport(transport, transport.Proxy), Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()

	req := httptest.NewRequest("GET", "http://allowed.example/", nil)
	req.RequestURI = ""
	resp, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.Nil(t, resp.Request.Context().Value(proxyHopKey{}))
	require.EqualValues(t, 1, contacted.Load())
	blocked := httptest.NewRequest("GET", "http://127.0.0.1/", nil)
	blocked.RequestURI = ""
	_, err = client.Do(blocked)
	require.ErrorIs(t, err, ErrBlocked)
	require.EqualValues(t, 1, contacted.Load())
}
