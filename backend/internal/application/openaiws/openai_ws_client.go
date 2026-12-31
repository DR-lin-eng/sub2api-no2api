package openaiws

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/chatgptcookies"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	coderws "github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const OpenAIWSMessageReadLimitBytes int64 = 132 * 1024 * 1024

const (
	openAIWSProxyTransportMaxIdleConns        = 128
	openAIWSProxyTransportMaxIdleConnsPerHost = 64
	openAIWSProxyTransportIdleConnTimeout     = 90 * time.Second
	openAIWSProxyClientCacheMaxEntries        = 256
	openAIWSProxyClientCacheIdleTTL           = 15 * time.Minute
)

// openAIWSClientConn 抽象 WS 客户端连接，便于替换底层实现。
type OpenAIWSClientConn interface {
	WriteJSON(ctx context.Context, value any) error
	ReadMessage(ctx context.Context) ([]byte, error)
	Ping(ctx context.Context) error
	Close() error
}

type openAIWSReadLimitSetter interface {
	SetReadLimit(int64)
}

// openAIWSIdlePingCapable is intentionally separate from openAIWSClientConn.
// A pool probe happens while no goroutine is reading an idle connection, which
// is not safe for every WebSocket implementation.
type openAIWSIdlePingCapable interface {
	SupportsIdlePingWithoutReader() bool
}

// openAIWSReaderLoopCapable marks implementations whose control frames are
// consumed only while ReadMessage is running. A pooled idle connection needs a
// resident bounded reader so the upstream can receive pong responses during
// long inter-turn gaps.
type openAIWSReaderLoopCapable interface {
	RequiresReaderLoop() bool
}

type openAIWSForceCloser interface {
	CloseNow() error
}

// openAIWSClientDialer 抽象 WS 建连器。
type OpenAIWSClientDialer interface {
	Dial(ctx context.Context, wsURL string, headers http.Header, proxyURL string) (OpenAIWSClientConn, int, http.Header, error)
}

type openAIWSTransportMetricsDialer interface {
	SnapshotTransportMetrics() OpenAIWSTransportMetricsSnapshot
}

type openAIWSRouteClientDialer interface {
	DialRoute(ctx context.Context, wsURL string, headers http.Header, route platformegress.Route) (OpenAIWSClientConn, int, http.Header, error)
}

type openAIWSProfileClientDialer interface {
	DialWithProfile(ctx context.Context, wsURL string, headers http.Header, proxyURL string, profile *tlsfingerprint.Profile) (OpenAIWSClientConn, int, http.Header, error)
}

type openAIWSProfileRouteClientDialer interface {
	DialRouteWithProfile(ctx context.Context, wsURL string, headers http.Header, route platformegress.Route, profile *tlsfingerprint.Profile) (OpenAIWSClientConn, int, http.Header, error)
}

func NewDefaultOpenAIWSClientDialer() OpenAIWSClientDialer {
	return NewConfiguredOpenAIWSClientDialer(nil)
}

func NewConfiguredOpenAIWSClientDialer(cfg *config.Config) OpenAIWSClientDialer {
	policy := platformegress.Policy{FreeBind: true}
	if cfg != nil {
		policy.IPv6Enabled = cfg.IPv6Egress.IsEnabled()
		policy.FreeBind = cfg.IPv6Egress.FreeBind
	}
	return &coderOpenAIWSClientDialer{
		proxyClients: make(map[string]*openAIWSProxyClientEntry),
		egressPolicy: policy,
		cfg:          cfg,
	}
}

type coderOpenAIWSClientDialer struct {
	proxyMu      sync.Mutex
	proxyClients map[string]*openAIWSProxyClientEntry
	proxyHits    atomic.Int64
	proxyMisses  atomic.Int64
	egressPolicy platformegress.Policy
	cfg          *config.Config
}

func (d *coderOpenAIWSClientDialer) currentEgressPolicy() platformegress.Policy {
	if d == nil || d.cfg == nil {
		if d == nil {
			return platformegress.Policy{}
		}
		return d.egressPolicy
	}
	policy := d.egressPolicy
	policy.IPv6Enabled = d.cfg.IPv6Egress.IsEnabled()
	policy.FreeBind = d.cfg.IPv6Egress.FreeBind
	return policy
}

// openAIWSHandshakeError keeps a bounded, non-logged HTTP error body so the
// Agent Identity recovery path can distinguish an invalid task from other
// 401 handshake failures.
type OpenAIWSHandshakeError struct {
	Body []byte
	Err  error
}

func (e *OpenAIWSHandshakeError) Error() string {
	if e == nil || e.Err == nil {
		return "openai ws handshake failed"
	}
	return e.Err.Error()
}

func (e *OpenAIWSHandshakeError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type openAIWSProxyClientEntry struct {
	client           *http.Client
	lastUsedUnixNano int64
}

func (d *coderOpenAIWSClientDialer) Dial(
	ctx context.Context,
	wsURL string,
	headers http.Header,
	proxyURL string,
) (OpenAIWSClientConn, int, http.Header, error) {
	route := platformegress.DirectRoute(false)
	if strings.TrimSpace(proxyURL) != "" {
		route = platformegress.ExternalProxyRoute(proxyURL)
	}
	return d.DialRouteWithProfile(ctx, wsURL, headers, route, nil)
}

func (d *coderOpenAIWSClientDialer) DialRoute(
	ctx context.Context,
	wsURL string,
	headers http.Header,
	route platformegress.Route,
) (OpenAIWSClientConn, int, http.Header, error) {
	return d.DialRouteWithProfile(ctx, wsURL, headers, route, nil)
}

func (d *coderOpenAIWSClientDialer) DialWithProfile(
	ctx context.Context,
	wsURL string,
	headers http.Header,
	proxyURL string,
	profile *tlsfingerprint.Profile,
) (OpenAIWSClientConn, int, http.Header, error) {
	route := platformegress.DirectRoute(false)
	if strings.TrimSpace(proxyURL) != "" {
		route = platformegress.ExternalProxyRoute(proxyURL)
	}
	return d.DialRouteWithProfile(ctx, wsURL, headers, route, profile)
}

func (d *coderOpenAIWSClientDialer) DialRouteWithProfile(
	ctx context.Context,
	wsURL string,
	headers http.Header,
	route platformegress.Route,
	profile *tlsfingerprint.Profile,
) (OpenAIWSClientConn, int, http.Header, error) {
	targetURL := strings.TrimSpace(wsURL)
	if targetURL == "" {
		return nil, 0, nil, errors.New("ws url is empty")
	}

	wrapped := &coderOpenAIWSClientConn{}
	opts := &coderws.DialOptions{
		HTTPHeader:      CloneHeader(headers),
		CompressionMode: coderws.CompressionContextTakeover,
		OnPingReceived: func(context.Context, []byte) bool {
			wrapped.upstreamPings.Add(1)
			return true
		},
	}
	policy := d.currentEgressPolicy()
	effective, err := platformegress.ApplyPolicy(route, policy)
	if err != nil {
		return nil, 0, nil, err
	}
	// With RASP enabled the handshake needs a guarded dialer even on the
	// profile-less route. Only wrap the handshake, never WS data frames.
	guard := rasp.Current()
	if guard != nil || codexsimulation.CLevelEnabled() || effective.Mode != platformegress.ModeDirect || profile != nil {
		proxyClient, err := d.routeHTTPClientWithProfile(effective, profile)
		if err != nil {
			return nil, 0, nil, err
		}
		opts.HTTPClient = proxyClient
	}

	conn, resp, err := coderws.Dial(ctx, targetURL, opts)
	if err != nil {
		status := 0
		respHeaders := http.Header(nil)
		if resp != nil {
			status = resp.StatusCode
			respHeaders = CloneHeader(resp.Header)
		}
		var body []byte
		if resp != nil && resp.Body != nil {
			body, _ = io.ReadAll(io.LimitReader(resp.Body, 8<<10))
			_ = resp.Body.Close()
		}
		if errors.Is(err, rasp.ErrBlocked) {
			return nil, 0, nil, rasp.ErrBlocked
		}
		return nil, status, respHeaders, &OpenAIWSHandshakeError{Body: body, Err: err}
	}
	// coder/websocket 默认单消息读取上限为 32KB，Codex WS 事件（如 rate_limits/大 delta）
	// 可能超过该阈值，需显式提高上限，避免本地 read_fail(message too big)。
	conn.SetReadLimit(ResolveOpenAIWSUpstreamMessageReadLimitBytes(d.cfg))
	respHeaders := http.Header(nil)
	if resp != nil {
		respHeaders = CloneHeader(resp.Header)
	}
	wrapped.conn = conn
	return wrapped, 0, respHeaders, nil
}

func dialOpenAIWSRoute(dialer OpenAIWSClientDialer, ctx context.Context, wsURL string, headers http.Header, route platformegress.Route) (OpenAIWSClientConn, int, http.Header, error) {
	if routed, ok := dialer.(openAIWSRouteClientDialer); ok {
		return routed.DialRoute(ctx, wsURL, headers, route)
	}
	return dialer.Dial(ctx, wsURL, headers, route.ProxyURL)
}

func DialOpenAIWSRouteWithProfile(
	dialer OpenAIWSClientDialer,
	ctx context.Context,
	wsURL string,
	headers http.Header,
	route platformegress.Route,
	profile *tlsfingerprint.Profile,
) (OpenAIWSClientConn, int, http.Header, error) {
	if routed, ok := dialer.(openAIWSProfileRouteClientDialer); ok {
		return routed.DialRouteWithProfile(ctx, wsURL, headers, route, profile)
	}
	if profiled, ok := dialer.(openAIWSProfileClientDialer); ok {
		return profiled.DialWithProfile(ctx, wsURL, headers, route.ProxyURL, profile)
	}
	return dialOpenAIWSRoute(dialer, ctx, wsURL, headers, route)
}

func (d *coderOpenAIWSClientDialer) proxyHTTPClient(proxy string) (*http.Client, error) {
	return d.routeHTTPClient(platformegress.ExternalProxyRoute(proxy))
}

func (d *coderOpenAIWSClientDialer) routeHTTPClient(route platformegress.Route) (*http.Client, error) {
	return d.routeHTTPClientWithProfile(route, nil)
}

func (d *coderOpenAIWSClientDialer) routeHTTPClientWithProfile(route platformegress.Route, profile *tlsfingerprint.Profile) (*http.Client, error) {
	if d == nil {
		return nil, errors.New("openai ws dialer is nil")
	}
	policy := d.currentEgressPolicy()
	effective, err := platformegress.ApplyPolicy(route, policy)
	if err != nil {
		return nil, err
	}
	cacheKey := effective.CacheKey()
	guard := rasp.Current()
	useEnvProxy := guard != nil && effective.Mode == platformegress.ModeDirect && profile == nil && !codexsimulation.CLevelEnabled()
	if useEnvProxy {
		cacheKey += "|env-proxy"
	}
	var parsedProxyURL *url.URL
	if effective.Mode == platformegress.ModeExternalProxy {
		cacheKey = strings.TrimSpace(effective.ProxyURL)
		parsedProxyURL, err = url.Parse(cacheKey)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy url: %w", err)
		}
	}
	if profile != nil {
		profile = profile.ForWebSocket()
	}
	if profileKey := tlsfingerprint.FingerprintKey(profile); profileKey != "" {
		cacheKey += "|tls:" + profileKey
	}
	now := time.Now().UnixNano()

	d.proxyMu.Lock()
	defer d.proxyMu.Unlock()
	if entry, ok := d.proxyClients[cacheKey]; ok && entry != nil && entry.client != nil {
		entry.lastUsedUnixNano = now
		d.proxyHits.Add(1)
		return entry.client, nil
	}
	d.cleanupProxyClientsLocked(now)
	transport := &http.Transport{
		MaxIdleConns:        openAIWSProxyTransportMaxIdleConns,
		MaxIdleConnsPerHost: openAIWSProxyTransportMaxIdleConnsPerHost,
		IdleConnTimeout:     openAIWSProxyTransportIdleConnTimeout,
		TLSHandshakeTimeout: 10 * time.Second,
		ForceAttemptHTTP2:   profile == nil,
	}
	switch effective.Mode {
	case platformegress.ModeExternalProxy:
		if profile == nil {
			transport.Proxy = http.ProxyURL(parsedProxyURL)
			break
		}
		switch strings.ToLower(parsedProxyURL.Scheme) {
		case "http":
			dialer := tlsfingerprint.NewHTTPProxyDialer(profile, parsedProxyURL)
			transport.DialTLSContext = dialer.DialTLSContext
		case "socks5", "socks5h":
			dialer := tlsfingerprint.NewSOCKS5ProxyDialer(profile, parsedProxyURL)
			transport.DialTLSContext = dialer.DialTLSContext
		case "https":
			dialer := tlsfingerprint.NewHTTPProxyDialer(profile, parsedProxyURL)
			transport.DialTLSContext = dialer.DialTLSContext
		default:
			transport.Proxy = http.ProxyURL(parsedProxyURL)
		}
	case platformegress.ModeIPv6Pool:
		dialContext, dialErr := platformegress.NewDialContext(effective, policy, platformegress.DialerOptions{})
		if dialErr != nil {
			return nil, dialErr
		}
		if profile == nil {
			transport.DialContext = dialContext
		} else {
			transport.DialTLSContext = tlsfingerprint.NewDialer(profile, dialContext).DialTLSContext
		}
	case platformegress.ModeDirect:
		if guard != nil {
			dialer := &net.Dialer{}
			if profile != nil {
				dialer.Timeout = platformegress.DefaultDialTimeout
				dialer.KeepAlive = platformegress.DefaultDialKeepAlive
			} else if useEnvProxy {
				// Keep the default client's proxy and connection settings.
				transport.Proxy = http.ProxyFromEnvironment
				dialer.Timeout, dialer.KeepAlive = 30*time.Second, 30*time.Second
			}
			guard.ProtectDialer(dialer)
			transport.DialContext = dialer.DialContext
		}
		if profile != nil {
			transport.DialTLSContext = tlsfingerprint.NewDialer(profile, transport.DialContext).DialTLSContext
		}
	default:
		return nil, fmt.Errorf("unsupported websocket egress mode %q", effective.Mode)
	}
	client := &http.Client{Transport: guard.WrapProxyTransport(transport, transport.Proxy)}
	if !useEnvProxy && codexsimulation.CLevelEnabled() {
		client.Jar = chatgptcookies.NewJar()
	}
	d.proxyClients[cacheKey] = &openAIWSProxyClientEntry{
		client:           client,
		lastUsedUnixNano: now,
	}
	d.ensureProxyClientCapacityLocked()
	d.proxyMisses.Add(1)
	return client, nil
}

func (d *coderOpenAIWSClientDialer) cleanupProxyClientsLocked(nowUnixNano int64) {
	if d == nil || len(d.proxyClients) == 0 {
		return
	}
	idleTTL := openAIWSProxyClientCacheIdleTTL
	if idleTTL <= 0 {
		return
	}
	now := time.Unix(0, nowUnixNano)
	for key, entry := range d.proxyClients {
		if entry == nil || entry.client == nil {
			delete(d.proxyClients, key)
			continue
		}
		lastUsed := time.Unix(0, entry.lastUsedUnixNano)
		if now.Sub(lastUsed) > idleTTL {
			closeOpenAIWSProxyClient(entry.client)
			delete(d.proxyClients, key)
		}
	}
}

func (d *coderOpenAIWSClientDialer) ensureProxyClientCapacityLocked() {
	if d == nil {
		return
	}
	maxEntries := openAIWSProxyClientCacheMaxEntries
	if maxEntries <= 0 {
		return
	}
	for len(d.proxyClients) > maxEntries {
		var oldestKey string
		var oldestLastUsed int64
		hasOldest := false
		for key, entry := range d.proxyClients {
			lastUsed := int64(0)
			if entry != nil {
				lastUsed = entry.lastUsedUnixNano
			}
			if !hasOldest || lastUsed < oldestLastUsed {
				hasOldest = true
				oldestKey = key
				oldestLastUsed = lastUsed
			}
		}
		if !hasOldest {
			return
		}
		if entry := d.proxyClients[oldestKey]; entry != nil {
			closeOpenAIWSProxyClient(entry.client)
		}
		delete(d.proxyClients, oldestKey)
	}
}

func closeOpenAIWSProxyClient(client *http.Client) {
	if client != nil && client.Transport != nil {
		client.CloseIdleConnections()
	}
}

func (d *coderOpenAIWSClientDialer) SnapshotTransportMetrics() OpenAIWSTransportMetricsSnapshot {
	if d == nil {
		return OpenAIWSTransportMetricsSnapshot{}
	}
	hits := d.proxyHits.Load()
	misses := d.proxyMisses.Load()
	total := hits + misses
	reuseRatio := 0.0
	if total > 0 {
		reuseRatio = float64(hits) / float64(total)
	}
	return OpenAIWSTransportMetricsSnapshot{
		ProxyClientCacheHits:   hits,
		ProxyClientCacheMisses: misses,
		TransportReuseRatio:    reuseRatio,
	}
}

type coderOpenAIWSClientConn struct {
	conn          *coderws.Conn
	upstreamPings atomic.Int64
}

func (c *coderOpenAIWSClientConn) SetReadLimit(limit int64) {
	if c == nil || c.conn == nil || limit <= 0 {
		return
	}
	c.conn.SetReadLimit(limit)
}

func (c *coderOpenAIWSClientConn) UpstreamPingCount() int64 {
	if c == nil {
		return 0
	}
	return c.upstreamPings.Load()
}

// openAIWSWriteContext stands in for the request context during one write:
// coder/websocket keeps a write's context on the connection until the next write.
type openAIWSWriteContext struct {
	request atomic.Pointer[context.Context]
}

var idleWriteContext = context.Background()

func (c *openAIWSWriteContext) release() {
	c.request.Store(&idleWriteContext)
}

func (c *openAIWSWriteContext) Deadline() (time.Time, bool) { return (*c.request.Load()).Deadline() }
func (c *openAIWSWriteContext) Done() <-chan struct{}       { return (*c.request.Load()).Done() }
func (c *openAIWSWriteContext) Err() error                  { return (*c.request.Load()).Err() }
func (c *openAIWSWriteContext) Value(key any) any           { return (*c.request.Load()).Value(key) }

func (c *coderOpenAIWSClientConn) WriteJSON(ctx context.Context, value any) error {
	if c == nil || c.conn == nil {
		return ErrOpenAIWSConnClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	writeCtx := &openAIWSWriteContext{}
	writeCtx.request.Store(&ctx)
	defer writeCtx.release()
	return wsjson.Write(writeCtx, c.conn, value)
}

func (c *coderOpenAIWSClientConn) ReadMessage(ctx context.Context) ([]byte, error) {
	if c == nil || c.conn == nil {
		return nil, ErrOpenAIWSConnClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}

	msgType, payload, err := c.conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	switch msgType {
	case coderws.MessageText, coderws.MessageBinary:
		return payload, nil
	default:
		return nil, ErrOpenAIWSConnClosed
	}
}

func (c *coderOpenAIWSClientConn) ReadFrame(ctx context.Context) (coderws.MessageType, []byte, error) {
	if c == nil || c.conn == nil {
		return coderws.MessageText, nil, ErrOpenAIWSConnClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	msgType, payload, err := c.conn.Read(ctx)
	if err != nil {
		return coderws.MessageText, nil, err
	}
	return msgType, payload, nil
}

func (c *coderOpenAIWSClientConn) WriteFrame(ctx context.Context, msgType coderws.MessageType, payload []byte) error {
	if c == nil || c.conn == nil {
		return ErrOpenAIWSConnClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	writeCtx := &openAIWSWriteContext{}
	writeCtx.request.Store(&ctx)
	defer writeCtx.release()
	return c.conn.Write(writeCtx, msgType, payload)
}

func (c *coderOpenAIWSClientConn) Ping(ctx context.Context) error {
	if c == nil || c.conn == nil {
		return ErrOpenAIWSConnClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return c.conn.Ping(ctx)
}

// SupportsIdlePingWithoutReader reports the actual coder/websocket contract.
// Conn.Ping waits for a pong, while control frames are only consumed by Read.
// The pool deliberately has no reader on an idle connection, so using Ping as
// a health probe would deterministically time out a healthy socket.
func (*coderOpenAIWSClientConn) SupportsIdlePingWithoutReader() bool {
	return false
}

func (*coderOpenAIWSClientConn) RequiresReaderLoop() bool { return true }

func (c *coderOpenAIWSClientConn) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	// Close 为幂等，忽略重复关闭错误。
	_ = c.conn.Close(coderws.StatusNormalClosure, "")
	_ = c.conn.CloseNow()
	return nil
}

func (c *coderOpenAIWSClientConn) CloseNow() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.CloseNow()
}

type OpenAIWSTransportMetricsSnapshot = domain.OpenAIWSTransportMetricsSnapshot
