package repository

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/proxyutil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"golang.org/x/net/http2"
)

// upstreamDeadPeer holds the process-wide opt-in dead-peer detection policy.
// nil (the default) keeps the Go dialer keep-alive defaults.
var upstreamDeadPeer atomic.Pointer[platformegress.DeadPeer]

func configureUpstreamDeadPeer(cfg *config.Config) {
	if cfg == nil || !cfg.Gateway.UpstreamTCPDeadPeer.Enabled {
		upstreamDeadPeer.Store(nil)
		return
	}
	policy := platformegress.DeadPeer{
		Idle:     time.Duration(cfg.Gateway.UpstreamTCPDeadPeer.IdleSeconds) * time.Second,
		Interval: time.Duration(cfg.Gateway.UpstreamTCPDeadPeer.IntervalSeconds) * time.Second,
		Count:    cfg.Gateway.UpstreamTCPDeadPeer.Count,
	}
	if !policy.Enabled() {
		upstreamDeadPeer.Store(nil)
		return
	}
	upstreamDeadPeer.Store(&policy)
}

func currentUpstreamDeadPeer() platformegress.DeadPeer {
	if policy := upstreamDeadPeer.Load(); policy != nil {
		return *policy
	}
	return platformegress.DeadPeer{}
}

func upstreamEgressDialerOptions() platformegress.DialerOptions {
	return platformegress.DialerOptions{
		Timeout:   defaultUpstreamDialTimeout,
		KeepAlive: defaultUpstreamDialKeepAlive,
		DeadPeer:  currentUpstreamDeadPeer(),
	}
}

func newUpstreamDialer() *net.Dialer {
	dialer := &net.Dialer{
		Timeout:   defaultUpstreamDialTimeout,
		KeepAlive: defaultUpstreamDialKeepAlive,
	}
	currentUpstreamDeadPeer().Apply(dialer)
	return dialer
}

// buildUpstreamTransport 构建上游请求的 Transport
// 使用配置文件中的连接池参数，支持生产环境调优
//
// 参数:
//   - settings: 连接池配置
//   - proxyURL: 代理 URL（nil 表示直连）
//
// 返回:
//   - *http.Transport: 配置好的 Transport 实例
//   - error: 代理配置错误
//
// Transport 参数说明:
//   - MaxIdleConns: 所有主机的最大空闲连接总数
//   - MaxIdleConnsPerHost: 每主机最大空闲连接数（影响连接复用率）
//   - MaxConnsPerHost: 每主机最大连接数（达到后新请求等待）
//   - IdleConnTimeout: 空闲连接超时（超时后关闭）
//   - ResponseHeaderTimeout: 等待响应头超时（不影响流式传输）
func buildUpstreamTransport(settings poolSettings, proxyURL *url.URL, protocolMode string) (*http.Transport, error) {
	return buildUpstreamTransportWithDialer(settings, proxyURL, protocolMode, newUpstreamDialer().DialContext)
}

func buildUpstreamTransportForRoute(settings poolSettings, proxyURL *url.URL, protocolMode string, route platformegress.Route, policy platformegress.Policy) (*http.Transport, error) {
	dialer := newUpstreamDialer()
	if proxyURL == nil {
		rasp.Current().ProtectDialer(dialer)
	}
	dialContext := dialer.DialContext
	if route.Mode == platformegress.ModeIPv6Pool {
		var err error
		dialContext, err = platformegress.NewDialContext(route, policy, upstreamEgressDialerOptions())
		if err != nil {
			return nil, err
		}
	}
	return buildUpstreamTransportWithDialer(settings, proxyURL, protocolMode, dialContext)
}

func buildUpstreamTransportWithDialer(settings poolSettings, proxyURL *url.URL, protocolMode string, dialContext func(context.Context, string, string) (net.Conn, error)) (*http.Transport, error) {
	transport := &http.Transport{
		DialContext:           dialContext,
		TLSHandshakeTimeout:   defaultUpstreamTLSHandshakeTimeout,
		MaxIdleConns:          settings.maxIdleConns,
		MaxIdleConnsPerHost:   settings.maxIdleConnsPerHost,
		MaxConnsPerHost:       settings.maxConnsPerHost,
		IdleConnTimeout:       settings.idleConnTimeout,
		ResponseHeaderTimeout: settings.responseHeaderTimeout,
	}
	switch protocolMode {
	case upstreamProtocolModeOpenAIH2:
		transport.ForceAttemptHTTP2 = true
		// 显式配置 http2 并启用 PING 健康探测，剔除代理/NAT 静默掐断的死连接，
		// 避免请求挂在死连接上直到 TCP 重传超时（分钟级）。
		if _, err := enableOpenAIHTTP2KeepAlive(transport); err != nil {
			return nil, err
		}
	case upstreamProtocolModeOpenAIH1:
		transport.ForceAttemptHTTP2 = false
		transport.TLSNextProto = make(map[string]func(string, *tls.Conn) http.RoundTripper)
	case upstreamProtocolModeOpenAIH1Fallback:
		// 显式禁用 HTTP/2，确保代理不兼容场景回退到 HTTP/1.1。
		transport.ForceAttemptHTTP2 = false
		transport.TLSNextProto = make(map[string]func(string, *tls.Conn) http.RoundTripper)
	}
	if err := proxyutil.ConfigureTransportProxy(transport, proxyURL); err != nil {
		return nil, err
	}
	return transport, nil
}

// enableOpenAIHTTP2KeepAlive 在 http.Transport 上显式配置 HTTP/2 并启用连接健康探测。
// Go 默认惰性配置 http2 且 ReadIdleTimeout=0（不发健康 PING），无法检测被代理/NAT
// 静默掐断的死连接。此处主动设置 ReadIdleTimeout/PingTimeout，让死连接被提前 PING
// 出并关闭，请求得以重建连接而非挂到 TCP 重传超时。返回底层 *http2.Transport 便于测试。
func enableOpenAIHTTP2KeepAlive(transport *http.Transport) (*http2.Transport, error) {
	h2, err := http2.ConfigureTransports(transport)
	if err != nil {
		return nil, err
	}
	if h2 != nil {
		h2.ReadIdleTimeout = openAIHTTP2ReadIdleTimeout
		h2.PingTimeout = openAIHTTP2PingTimeout
	}
	return h2, nil
}

// buildUpstreamTransportWithTLSFingerprint 构建带 TLS 指纹伪装的 Transport
// 使用 utls 库模拟 Claude CLI 的 TLS 指纹
//
// 参数:
//   - settings: 连接池配置
//   - proxyURL: 代理 URL（nil 表示直连）
//   - profile: TLS 指纹配置
//
// 返回:
//   - *http.Transport: 配置好的 Transport 实例
//   - error: 配置错误
//
// 代理类型处理:
//   - nil/空: 直连，使用 TLSFingerprintDialer
//   - http/https: HTTP 代理，使用 HTTPProxyDialer（CONNECT 隧道 + utls 握手）
//   - socks5: SOCKS5 代理，使用 SOCKS5ProxyDialer（SOCKS5 隧道 + utls 握手）
func buildUpstreamTransportWithTLSFingerprint(settings poolSettings, proxyURL *url.URL, profile *tlsfingerprint.Profile) (*http.Transport, error) {
	route := platformegress.DirectRoute(false)
	if proxyURL != nil {
		route = platformegress.ExternalProxyRoute(proxyURL.String())
	}
	return buildUpstreamTransportWithTLSFingerprintForRoute(settings, proxyURL, profile, route, platformegress.Policy{IPv6Enabled: true, FreeBind: true}, false)
}

func buildUpstreamTransportWithTLSFingerprintForRoute(settings poolSettings, proxyURL *url.URL, profile *tlsfingerprint.Profile, route platformegress.Route, policy platformegress.Policy, validateResolvedIP bool) (*http.Transport, error) {
	// net/http's HTTP/2 upgrade path requires a concrete *tls.Conn, while the
	// fingerprint dialer intentionally returns *utls.UConn. Keep the wire
	// fingerprint parameters but pin this adapter to HTTP/1.1 so an h2 ALPN
	// response can never be parsed by the HTTP/1 transport.
	effectiveProfile := profile.ForHTTP1()
	transport := &http.Transport{
		MaxIdleConns:          settings.maxIdleConns,
		MaxIdleConnsPerHost:   settings.maxIdleConnsPerHost,
		MaxConnsPerHost:       settings.maxConnsPerHost,
		IdleConnTimeout:       settings.idleConnTimeout,
		ResponseHeaderTimeout: settings.responseHeaderTimeout,
		// Disable automatic HTTP/2 because DialTLSContext returns a uTLS
		// connection rather than the *tls.Conn required by net/http.
		ForceAttemptHTTP2: false,
		TLSNextProto:      make(map[string]func(string, *tls.Conn) http.RoundTripper),
	}

	// 根据代理类型选择合适的 TLS 指纹 Dialer
	if proxyURL == nil {
		// 直连：使用 TLSFingerprintDialer
		slog.Debug("tls_fingerprint_transport_direct")
		var baseDialer func(context.Context, string, string) (net.Conn, error)
		if route.Mode == platformegress.ModeIPv6Pool {
			var err error
			baseDialer, err = platformegress.NewDialContext(route, policy, upstreamEgressDialerOptions())
			if err != nil {
				return nil, err
			}
		}
		if baseDialer == nil && (currentUpstreamDeadPeer().Enabled() || rasp.Current() != nil) {
			direct := newUpstreamDialer()
			rasp.Current().ProtectDialer(direct)
			baseDialer = direct.DialContext
		}
		if validateResolvedIP {
			baseDialer = validatedUpstreamDialContext(baseDialer, route.Mode == platformegress.ModeIPv6Pool)
		}
		dialer := tlsfingerprint.NewDialer(effectiveProfile, baseDialer)
		transport.DialTLSContext = dialer.DialTLSContext
	} else {
		scheme := strings.ToLower(proxyURL.Scheme)
		switch scheme {
		case "socks5", "socks5h":
			// SOCKS5 代理：使用 SOCKS5ProxyDialer
			slog.Debug("tls_fingerprint_transport_socks5", "proxy", proxyURL.Host)
			socks5Dialer := tlsfingerprint.NewSOCKS5ProxyDialer(effectiveProfile, proxyURL)
			transport.DialTLSContext = socks5Dialer.DialTLSContext
		case "https":
			// The dialer establishes the proxy's TLS layer with the platform
			// verifier, then uses uTLS inside the CONNECT tunnel for the target.
			slog.Debug("tls_fingerprint_transport_https_proxy_connect", "proxy", proxyURL.Host)
			httpDialer := tlsfingerprint.NewHTTPProxyDialer(effectiveProfile, proxyURL)
			transport.DialTLSContext = httpDialer.DialTLSContext
		case "http":
			// HTTP/HTTPS 代理：使用 HTTPProxyDialer（CONNECT 隧道）
			slog.Debug("tls_fingerprint_transport_http_connect", "proxy", proxyURL.Host)
			httpDialer := tlsfingerprint.NewHTTPProxyDialer(effectiveProfile, proxyURL)
			transport.DialTLSContext = httpDialer.DialTLSContext
		default:
			// 未知代理类型，回退到普通代理配置（无 TLS 指纹）
			slog.Debug("tls_fingerprint_transport_unknown_scheme_fallback", "scheme", scheme)
			if err := proxyutil.ConfigureTransportProxy(transport, proxyURL); err != nil {
				return nil, err
			}
		}
	}

	return transport, nil
}
