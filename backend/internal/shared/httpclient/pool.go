// Package httpclient 提供共享 HTTP 客户端池
//
// 性能优化说明：
// 原实现在多个服务中重复创建 http.Client：
// 1. proxy_probe_service.go: 每次探测创建新客户端
// 2. pricing_service.go: 每次请求创建新客户端
// 3. turnstile_service.go: 每次验证创建新客户端
// 4. github_release_service.go: 每次请求创建新客户端
// 5. claude_usage_service.go: 每次请求创建新客户端
//
// 新实现使用统一的客户端池：
// 1. 相同配置复用同一 http.Client 实例
// 2. 复用 Transport 连接池，减少 TCP/TLS 握手开销
// 3. 支持 HTTP/HTTPS/SOCKS5/SOCKS5H 代理
// 4. 代理配置失败时直接返回错误，不会回退到直连（避免 IP 关联风险）
package httpclient

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/chatgptcookies"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/proxyurl"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/proxyutil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/servertiming"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
)

// Transport 连接池默认配置
const (
	defaultMaxIdleConns        = 100              // 最大空闲连接数
	defaultMaxIdleConnsPerHost = 10               // 每个主机最大空闲连接数
	defaultIdleConnTimeout     = 90 * time.Second // 空闲连接超时时间（建议小于上游 LB 超时）
	defaultDialTimeout         = 5 * time.Second  // TCP 连接超时（含代理握手），代理不通时快速失败
	defaultTLSHandshakeTimeout = 5 * time.Second  // TLS 握手超时
	validatedHostTTL           = 30 * time.Second // DNS Rebinding 校验缓存 TTL
	sharedClientIdleTTL        = 10 * time.Minute
	sharedClientMaxEntries     = 256
	validatedHostMaxEntries    = 1024
)

// Options 定义共享 HTTP 客户端的构建参数
type Options struct {
	ProxyURL              string        // 代理 URL（支持 http/https/socks5/socks5h）
	Timeout               time.Duration // 请求总超时时间
	ResponseHeaderTimeout time.Duration // 等待响应头超时时间
	InsecureSkipVerify    bool          // 是否跳过 TLS 证书验证（已禁用，不允许设置为 true）
	ValidateResolvedIP    bool          // 是否校验解析后的 IP（防止 DNS Rebinding）
	AllowPrivateHosts     bool          // 允许私有地址解析（与 ValidateResolvedIP 一起使用）

	// 可选的连接池参数（不设置则使用默认值）
	MaxIdleConns        int // 最大空闲连接总数（默认 100）
	MaxIdleConnsPerHost int // 每主机最大空闲连接（默认 10）
	MaxConnsPerHost     int // 每主机最大连接数（默认 0 无限制）

	// EgressRoute and EgressPolicy are normally populated by GetClientForContext.
	// They remain value fields so a route change creates a distinct bounded pool
	// entry and cannot reuse a connection opened with another account address.
	EgressRoute  platformegress.Route
	EgressPolicy platformegress.Policy
}

type sharedClientEntry struct {
	client   *http.Client
	lastUsed time.Time
}

type sharedClientPool struct {
	mu      sync.Mutex
	entries map[string]sharedClientEntry
	now     func() time.Time
}

func newSharedClientPool() *sharedClientPool {
	return &sharedClientPool{
		entries: make(map[string]sharedClientEntry),
		now:     time.Now,
	}
}

// sharedClients 存储按配置参数缓存的 http.Client 实例。
var sharedClients = newSharedClientPool()

// 允许测试替换解析函数，生产默认返回已校验且可固定连接的 IP。
var resolveValidatedIPs = urlvalidator.ResolvePublicIPs

// GetClient 返回共享的 HTTP 客户端实例
// 性能优化：相同配置复用同一客户端，避免重复创建 Transport
// 安全说明：代理配置失败时直接返回错误，不会回退到直连，避免 IP 关联风险
func GetClient(opts Options) (*http.Client, error) {
	key := buildClientKey(opts)
	if client := sharedClients.get(key); client != nil {
		return client, nil
	}

	client, err := buildClient(opts)
	if err != nil {
		return nil, err
	}

	return sharedClients.store(key, client), nil
}

// GetClientForContext applies an account-scoped egress route carried by ctx.
// An explicit proxy remains authoritative and is never replaced by a source
// address route.
func GetClientForContext(ctx context.Context, opts Options) (*http.Client, error) {
	if strings.TrimSpace(opts.ProxyURL) == "" {
		if routed, ok := platformegress.FromContext(ctx); ok {
			opts.EgressRoute = routed.Route
			opts.EgressPolicy = routed.Policy
		}
	}
	return GetClient(opts)
}

func (p *sharedClientPool) get(key string) *http.Client {
	if p == nil {
		return nil
	}
	now := p.currentTime()
	p.mu.Lock()
	toClose := p.evictExpiredLocked(now)
	entry, ok := p.entries[key]
	if ok && entry.client != nil {
		entry.lastUsed = now
		p.entries[key] = entry
	}
	p.mu.Unlock()
	closeHTTPClients(toClose)
	if !ok {
		return nil
	}
	return entry.client
}

func (p *sharedClientPool) store(key string, client *http.Client) *http.Client {
	if p == nil || client == nil {
		return client
	}
	now := p.currentTime()
	p.mu.Lock()
	toClose := p.evictExpiredLocked(now)
	if existing, ok := p.entries[key]; ok && existing.client != nil {
		existing.lastUsed = now
		p.entries[key] = existing
		p.mu.Unlock()
		closeHTTPClients(append(toClose, client))
		return existing.client
	}
	for len(p.entries) >= sharedClientMaxEntries {
		oldestKey := p.oldestKeyLocked()
		oldest := p.entries[oldestKey]
		delete(p.entries, oldestKey)
		if oldest.client != nil {
			toClose = append(toClose, oldest.client)
		}
	}
	p.entries[key] = sharedClientEntry{client: client, lastUsed: now}
	p.mu.Unlock()
	closeHTTPClients(toClose)
	return client
}

func (p *sharedClientPool) currentTime() time.Time {
	if p != nil && p.now != nil {
		return p.now()
	}
	return time.Now()
}

func (p *sharedClientPool) evictExpiredLocked(now time.Time) []*http.Client {
	var toClose []*http.Client
	for key, entry := range p.entries {
		if entry.client == nil || now.Sub(entry.lastUsed) >= sharedClientIdleTTL {
			delete(p.entries, key)
			if entry.client != nil {
				toClose = append(toClose, entry.client)
			}
		}
	}
	return toClose
}

func (p *sharedClientPool) oldestKeyLocked() string {
	var oldestKey string
	var oldestAt time.Time
	for key, entry := range p.entries {
		if oldestKey == "" || entry.lastUsed.Before(oldestAt) {
			oldestKey = key
			oldestAt = entry.lastUsed
		}
	}
	return oldestKey
}

func closeHTTPClients(clients []*http.Client) {
	for _, client := range clients {
		if client != nil {
			client.CloseIdleConnections()
		}
	}
}

func buildClient(opts Options) (*http.Client, error) {
	transport, err := buildTransport(opts)
	if err != nil {
		return nil, err
	}

	var rt http.RoundTripper = transport
	if opts.ValidateResolvedIP && !opts.AllowPrivateHosts {
		rt = newValidatedTransport(transport)
	}
	rt = servertiming.WrapRoundTripper(rasp.Current().WrapTransport(rt))
	client := &http.Client{
		Transport: rt,
		Timeout:   opts.Timeout,
	}
	if codexsimulation.CLevelEnabled() {
		client.Jar = chatgptcookies.NewJar()
	}
	return client, nil
}

func buildTransport(opts Options) (*http.Transport, error) {
	// 使用自定义值或默认值
	maxIdleConns := opts.MaxIdleConns
	if maxIdleConns <= 0 {
		maxIdleConns = defaultMaxIdleConns
	}
	maxIdleConnsPerHost := opts.MaxIdleConnsPerHost
	if maxIdleConnsPerHost <= 0 {
		maxIdleConnsPerHost = defaultMaxIdleConnsPerHost
	}

	dialer := &net.Dialer{Timeout: defaultDialTimeout}
	if strings.TrimSpace(opts.ProxyURL) == "" {
		rasp.Current().ProtectDialer(dialer)
	}
	dialContext := dialer.DialContext
	if strings.TrimSpace(opts.ProxyURL) == "" && opts.EgressRoute.Mode != "" {
		effective, err := platformegress.ApplyPolicy(opts.EgressRoute, opts.EgressPolicy)
		if err != nil {
			return nil, err
		}
		if effective.Mode == platformegress.ModeIPv6Pool {
			dialContext, err = platformegress.NewDialContext(effective, opts.EgressPolicy, platformegress.DialerOptions{
				Timeout: defaultDialTimeout,
			})
			if err != nil {
				return nil, err
			}
		}
	}

	transport := &http.Transport{
		DialContext:           dialContext,
		TLSHandshakeTimeout:   defaultTLSHandshakeTimeout,
		MaxIdleConns:          maxIdleConns,
		MaxIdleConnsPerHost:   maxIdleConnsPerHost,
		MaxConnsPerHost:       opts.MaxConnsPerHost, // 0 表示无限制
		IdleConnTimeout:       defaultIdleConnTimeout,
		ResponseHeaderTimeout: opts.ResponseHeaderTimeout,
	}

	if opts.InsecureSkipVerify {
		// 安全要求：禁止跳过证书验证，避免中间人攻击。
		return nil, fmt.Errorf("insecure_skip_verify is not allowed; install a trusted certificate instead")
	}

	_, parsed, err := proxyurl.Parse(opts.ProxyURL)
	if err != nil {
		return nil, err
	}
	if parsed == nil {
		return transport, nil
	}

	if err := proxyutil.ConfigureTransportProxy(transport, parsed); err != nil {
		return nil, err
	}

	return transport, nil
}

func buildClientKey(opts Options) string {
	return fmt.Sprintf("%s|%s|%s|%t|%t|%t|%d|%d|%d|%s|%t|%t",
		strings.TrimSpace(opts.ProxyURL),
		opts.Timeout.String(),
		opts.ResponseHeaderTimeout.String(),
		opts.InsecureSkipVerify,
		opts.ValidateResolvedIP,
		opts.AllowPrivateHosts,
		opts.MaxIdleConns,
		opts.MaxIdleConnsPerHost,
		opts.MaxConnsPerHost,
		opts.EgressRoute.CacheKey(),
		opts.EgressPolicy.IPv6Enabled,
		opts.EgressPolicy.FreeBind,
	)
}

type validatedTransport struct {
	base               http.RoundTripper
	validatedTargetsMu sync.Mutex
	validatedTargets   map[string]validatedTarget
	now                func() time.Time
}

type validatedTarget struct {
	ips       []netip.Addr
	expiresAt time.Time
}

func newValidatedTransport(base http.RoundTripper) *validatedTransport {
	return &validatedTransport{
		base:             base,
		validatedTargets: make(map[string]validatedTarget),
		now:              time.Now,
	}
}

func (t *validatedTransport) validatedIPs(host string, now time.Time) ([]netip.Addr, bool) {
	if t == nil {
		return nil, false
	}
	t.validatedTargetsMu.Lock()
	defer t.validatedTargetsMu.Unlock()
	target, ok := t.validatedTargets[host]
	if !ok || !now.Before(target.expiresAt) {
		if ok {
			delete(t.validatedTargets, host)
		}
		return nil, false
	}
	return append([]netip.Addr(nil), target.ips...), true
}

func (t *validatedTransport) markValidatedIPs(host string, ips []netip.Addr, now time.Time) {
	if t == nil {
		return
	}
	t.validatedTargetsMu.Lock()
	for cachedHost, target := range t.validatedTargets {
		if !now.Before(target.expiresAt) {
			delete(t.validatedTargets, cachedHost)
		}
	}
	if _, exists := t.validatedTargets[host]; !exists && len(t.validatedTargets) >= validatedHostMaxEntries {
		var earliestHost string
		var earliestExpiry time.Time
		for cachedHost, target := range t.validatedTargets {
			if earliestHost == "" || target.expiresAt.Before(earliestExpiry) {
				earliestHost = cachedHost
				earliestExpiry = target.expiresAt
			}
		}
		delete(t.validatedTargets, earliestHost)
	}
	t.validatedTargets[host] = validatedTarget{
		ips:       append([]netip.Addr(nil), ips...),
		expiresAt: now.Add(validatedHostTTL),
	}
	t.validatedTargetsMu.Unlock()
}

func (t *validatedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t == nil || t.base == nil {
		return nil, fmt.Errorf("validated transport base is nil")
	}
	if req == nil || req.URL == nil {
		return nil, fmt.Errorf("validated transport request is nil")
	}
	host := strings.ToLower(strings.TrimSpace(req.URL.Hostname()))
	if host == "" {
		return nil, fmt.Errorf("validated transport request host is empty")
	}
	now := time.Now()
	if t.now != nil {
		now = t.now()
	}
	ips, ok := t.validatedIPs(host, now)
	if !ok {
		var err error
		ips, err = resolveValidatedIPs(req.Context(), host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("validated transport request host has no usable addresses")
		}
		t.markValidatedIPs(host, ips, now)
	}
	var failures []error
	for index, ip := range ips {
		pinned, err := pinRequestToIP(req, host, ip)
		if err != nil {
			return nil, err
		}
		if index > 0 && req.Body != nil && req.Body != http.NoBody {
			if req.GetBody == nil {
				return nil, errors.Join(failures...)
			}
			pinned.Body, err = req.GetBody()
			if err != nil {
				return nil, err
			}
		}
		resp, roundTripErr := t.roundTripPinned(pinned, host)
		if roundTripErr == nil {
			if resp != nil {
				resp.Request = req
			}
			return resp, nil
		}
		failures = append(failures, roundTripErr)
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
	}
	if len(failures) == 0 {
		return nil, fmt.Errorf("validated transport request failed without a dial attempt")
	}
	return nil, errors.Join(failures...)
}

func pinRequestToIP(req *http.Request, host string, ip netip.Addr) (*http.Request, error) {
	pinned := req.Clone(req.Context())
	port := req.URL.Port()
	if port == "" {
		port = "443"
		if strings.EqualFold(req.URL.Scheme, "http") {
			port = "80"
		}
	}
	pinned.URL.Host = net.JoinHostPort(ip.String(), port)
	if pinned.Host == "" {
		pinned.Host = req.URL.Host
	}
	return pinned, nil
}

func (t *validatedTransport) roundTripPinned(req *http.Request, host string) (*http.Response, error) {
	base, ok := t.base.(*http.Transport)
	if !ok {
		return t.base.RoundTrip(req)
	}
	transport := base.Clone()
	if transport.TLSClientConfig == nil {
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	} else {
		transport.TLSClientConfig = transport.TLSClientConfig.Clone()
	}
	transport.TLSClientConfig.ServerName = host
	defer transport.CloseIdleConnections()
	return transport.RoundTrip(req)
}

func (t *validatedTransport) CloseIdleConnections() {
	if t == nil {
		return
	}
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}
