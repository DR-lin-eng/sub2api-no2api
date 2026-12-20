package rasp

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
)

var (
	ec2MetadataIPv6 = netip.MustParseAddr("fd00:ec2::254")
	ecsMetadataIPv4 = netip.MustParseAddr("100.100.100.200")
)

// CheckURL runs on each request, including pooled connections and redirects.
// It neither resolves proxy-side hostnames locally nor inspects request bodies.
func (g *Guard) CheckURL(ctx context.Context, u *url.URL) error {
	if g == nil {
		return nil
	}
	if u == nil || u.User != nil || u.Opaque != "" || !equalAny(u.Scheme, "http", "https", "ws", "wss") {
		return g.match(ctx, networkURL, "url")
	}
	host := strings.TrimSuffix(u.Hostname(), ".")
	switch {
	case host == "":
		return g.match(ctx, networkURL, "url")
	case equalAny(host, "metadata.google.internal", "metadata.goog", "instance-data.ec2.internal"):
		return g.match(ctx, networkMetadata, "url")
	case isLocalhost(host):
		if !g.allowPrivate {
			return g.match(ctx, networkNonPublic, "url")
		}
	case strings.Contains(host, ":") || host[0] >= '0' && host[0] <= '9':
		if ip, err := netip.ParseAddr(host); err == nil {
			return g.checkIP(ctx, ip, "url")
		}
	}
	return nil
}

func isLocalhost(host string) bool {
	const suffix = ".localhost"
	return strings.EqualFold(host, "localhost") ||
		len(host) > len(suffix) && strings.EqualFold(host[len(host)-len(suffix):], suffix)
}

// CheckRequest consumes the body on denial, just as RoundTrip would. Neither
// an initial rejection nor a rejected redirect will reach the base transport.
func (g *Guard) CheckRequest(req *http.Request) error {
	if g == nil {
		return nil
	}
	if err := g.CheckURL(req.Context(), req.URL); err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return err
	}
	return nil
}

func (g *Guard) checkIP(ctx context.Context, ip netip.Addr, op string) error {
	ip = ip.Unmap()
	if ip.IsLinkLocalUnicast() || ip == ec2MetadataIPv6 || ip == ecsMetadataIPv4 {
		return g.match(ctx, networkMetadata, op)
	}
	if g.allowPrivate && ip.Zone() == "" && (ip.IsPrivate() || ip.IsLoopback()) {
		return nil
	}
	if urlvalidator.ValidatePublicIP(ip) != nil {
		return g.match(ctx, networkNonPublic, op)
	}
	return nil
}

// ProtectDialer checks the numeric address chosen by net.Dialer immediately
// before connect(2). No second DNS lookup, replacement of the target, or
// change to the transport's TLS identity. Only install on destination dialers,
// never on the connection to an administrator-configured proxy.
func (g *Guard) ProtectDialer(d *net.Dialer) {
	if g == nil || d == nil {
		return
	}
	previous, previousCtx := d.Control, d.ControlContext
	d.ControlContext = func(ctx context.Context, network, address string, raw syscall.RawConn) error {
		if strings.HasPrefix(network, "tcp") && ctx.Value(proxyHopKey{}) == nil {
			target, err := netip.ParseAddrPort(address)
			if err != nil {
				if err := g.match(ctx, networkURL, "connect"); err != nil {
					return err
				}
			} else if err := g.checkIP(ctx, target.Addr(), "connect"); err != nil {
				return err
			}
		}
		if previousCtx != nil {
			return previousCtx(ctx, network, address, raw)
		}
		if previous != nil {
			return previous(network, address, raw)
		}
		return nil
	}
}

type guardedTransport struct {
	guard *Guard
	base  http.RoundTripper
	proxy func(*http.Request) (*url.URL, error)
}

// proxyHopKey is set only by a trusted transport's configured proxy selector.
// Request headers cannot disable numeric checks on direct connections.
type proxyHopKey struct{}

func (g *Guard) WrapTransport(base http.RoundTripper) http.RoundTripper {
	return g.WrapProxyTransport(base, nil)
}

// WrapProxyTransport supports clients with per-request proxy selection. The URL
// is checked on every hop. A proxy's own address is not the destination IP.
func (g *Guard) WrapProxyTransport(base http.RoundTripper, proxy func(*http.Request) (*url.URL, error)) http.RoundTripper {
	if g == nil {
		return base
	}
	if base == nil {
		base = http.DefaultTransport
	}
	return &guardedTransport{guard: g, base: base, proxy: proxy}
}

func (t *guardedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.guard.CheckRequest(req); err != nil {
		return nil, err
	}
	original := req
	if t.proxy != nil {
		if proxy, err := t.proxy(req); err == nil && proxy != nil {
			req = req.WithContext(context.WithValue(req.Context(), proxyHopKey{}, true))
		}
	}
	resp, err := t.base.RoundTrip(req)
	if resp != nil && req != original {
		// A caller may reuse resp.Request.Context() for another destination.
		resp.Request = original
	}
	return resp, err
}

func (t *guardedTransport) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}
