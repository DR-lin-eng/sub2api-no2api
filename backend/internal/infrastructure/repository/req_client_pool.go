package repository

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/chatgptcookies"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/proxyurl"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/servertiming"

	"github.com/imroc/req/v3"
)

// reqClientOptions 定义 req 客户端的构建参数
type reqClientOptions struct {
	ProxyURL     string        // 代理 URL（支持 http/https/socks5）
	Timeout      time.Duration // 请求超时时间
	Impersonate  bool          // 是否模拟浏览器指纹（当前为 Firefox，Cloudflare 对旧 Chrome 组合会发起质询）
	ForceHTTP2   bool          // 是否强制使用 HTTP/2
	EgressRoute  platformegress.Route
	EgressPolicy platformegress.Policy
}

const (
	sharedReqClientMaxEntries = 256
	sharedReqClientIdleTTL    = 10 * time.Minute
)

type sharedReqClientEntry struct {
	client   *req.Client
	lastUsed time.Time
}

type sharedReqClientPool struct {
	mu      sync.Mutex
	entries map[string]sharedReqClientEntry
	now     func() time.Time
}

func newSharedReqClientPool() *sharedReqClientPool {
	return &sharedReqClientPool{
		entries: make(map[string]sharedReqClientEntry),
		now:     time.Now,
	}
}

// sharedReqClients 存储按配置参数缓存的 req 客户端实例
//
// 性能优化说明：
// 原实现在每次 OAuth 刷新时都创建新的 req.Client：
// 1. claude_oauth_service.go: 每次刷新创建新客户端
// 2. openai_oauth_service.go: 每次刷新创建新客户端
// 3. gemini_oauth_client.go: 每次刷新创建新客户端
//
// 新实现使用有界缓存复用客户端：
// 1. 相同配置（代理+超时+模拟设置）复用同一客户端
// 2. 复用底层连接池，减少 TLS 握手开销
// 3. 并发插入时关闭未采用的重复客户端
var sharedReqClients = newSharedReqClientPool()

// getSharedReqClient 获取共享的 req 客户端实例
// 性能优化：相同配置复用同一客户端，避免重复创建
func getSharedReqClient(opts reqClientOptions) (*req.Client, error) {
	key := buildReqClientKey(opts)
	if client := sharedReqClients.get(key); client != nil {
		return client, nil
	}

	client := req.C().SetTimeout(opts.Timeout)
	if codexsimulation.CLevelEnabled() {
		client.SetCookieJar(chatgptcookies.NewJar())
	}
	if opts.ForceHTTP2 {
		client = client.EnableForceHTTP2()
	}
	if opts.Impersonate {
		// chatgpt.com's Cloudflare edge challenges the stale Chrome/120
		// Client-Hints profile used by req. Firefox's coherent TLS/header
		// profile is accepted for the privacy settings and account metadata
		// endpoints while leaving non-impersonated OAuth clients unchanged.
		client = client.ImpersonateFirefox()
	}
	trimmed, _, err := proxyurl.Parse(opts.ProxyURL)
	if err != nil {
		return nil, err
	}
	if trimmed != "" {
		client.SetProxyURL(trimmed)
	} else if opts.EgressRoute.Mode != "" {
		effective, err := platformegress.ApplyPolicy(opts.EgressRoute, opts.EgressPolicy)
		if err != nil {
			return nil, err
		}
		if effective.Mode == platformegress.ModeIPv6Pool {
			dialContext, err := platformegress.NewDialContext(effective, opts.EgressPolicy, platformegress.DialerOptions{})
			if err != nil {
				return nil, err
			}
			client.SetDial(dialContext)
		}
	}
	client = instrumentReqClient(client)

	return sharedReqClients.store(key, client), nil
}

func getSharedReqClientForContext(ctx context.Context, opts reqClientOptions) (*req.Client, error) {
	if strings.TrimSpace(opts.ProxyURL) == "" {
		if routed, ok := platformegress.FromContext(ctx); ok {
			opts.EgressRoute = routed.Route
			opts.EgressPolicy = routed.Policy
		}
	}
	return getSharedReqClient(opts)
}

func applyContextEgressToReqClient(ctx context.Context, client *req.Client, proxyURL string) error {
	if client == nil || strings.TrimSpace(proxyURL) != "" {
		return nil
	}
	routed, ok := platformegress.FromContext(ctx)
	if !ok {
		return nil
	}
	effective, err := platformegress.ApplyPolicy(routed.Route, routed.Policy)
	if err != nil {
		return err
	}
	if effective.Mode != platformegress.ModeIPv6Pool {
		return nil
	}
	dialContext, err := platformegress.NewDialContext(effective, routed.Policy, platformegress.DialerOptions{})
	if err != nil {
		return err
	}
	client.SetDial(dialContext)
	return nil
}

func (p *sharedReqClientPool) get(key string) *req.Client {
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
	closeReqClients(toClose)
	if !ok {
		return nil
	}
	return entry.client
}

func (p *sharedReqClientPool) store(key string, client *req.Client) *req.Client {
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
		closeReqClients(append(toClose, client))
		return existing.client
	}
	for len(p.entries) >= sharedReqClientMaxEntries {
		oldestKey := p.oldestKeyLocked()
		oldest := p.entries[oldestKey]
		delete(p.entries, oldestKey)
		if oldest.client != nil {
			toClose = append(toClose, oldest.client)
		}
	}
	p.entries[key] = sharedReqClientEntry{client: client, lastUsed: now}
	p.mu.Unlock()
	closeReqClients(toClose)
	return client
}

func (p *sharedReqClientPool) currentTime() time.Time {
	if p != nil && p.now != nil {
		return p.now()
	}
	return time.Now()
}

func (p *sharedReqClientPool) evictExpiredLocked(now time.Time) []*req.Client {
	var toClose []*req.Client
	for key, entry := range p.entries {
		if entry.client == nil || now.Sub(entry.lastUsed) >= sharedReqClientIdleTTL {
			delete(p.entries, key)
			if entry.client != nil {
				toClose = append(toClose, entry.client)
			}
		}
	}
	return toClose
}

func (p *sharedReqClientPool) oldestKeyLocked() string {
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

func closeReqClients(clients []*req.Client) {
	for _, client := range clients {
		if client != nil && client.GetClient() != nil {
			client.GetClient().CloseIdleConnections()
		}
	}
}

func instrumentReqClient(client *req.Client) *req.Client {
	if client == nil {
		return nil
	}
	protectReqDialer(client)
	guard := rasp.Current()
	proxy := client.GetTransport().Proxy
	client.GetTransport().WrapRoundTripFunc(func(rt http.RoundTripper) req.HttpRoundTripFunc {
		timed := servertiming.WrapRoundTripper(guard.WrapProxyTransport(rt, proxy))
		return timed.RoundTrip
	})
	return client
}

func protectReqDialer(client *req.Client) {
	// Preserve an existing account-bound dialer. req uses a zero-value
	// net.Dialer when it has no explicit DialContext.
	if g := rasp.Current(); g != nil && client.GetTransport().DialContext == nil {
		dialer := &net.Dialer{}
		g.ProtectDialer(dialer)
		client.SetDial(dialer.DialContext)
	}
}

func buildReqClientKey(opts reqClientOptions) string {
	base := fmt.Sprintf("%s|%s|%t|%t",
		strings.TrimSpace(opts.ProxyURL),
		opts.Timeout.String(),
		opts.Impersonate,
		opts.ForceHTTP2,
	)
	if opts.EgressRoute.Mode == "" && !opts.EgressPolicy.IPv6Enabled && !opts.EgressPolicy.FreeBind {
		return base
	}
	return fmt.Sprintf("%s|%s|%t|%t",
		base,
		opts.EgressRoute.CacheKey(),
		opts.EgressPolicy.IPv6Enabled,
		opts.EgressPolicy.FreeBind,
	)
}

// CreatePrivacyReqClient creates an HTTP client for OpenAI privacy settings API
// This is exported for use by OpenAIPrivacyService
// Uses Firefox TLS fingerprint impersonation to avoid stale Chrome Cloudflare challenges.
func CreatePrivacyReqClient(ctx context.Context, proxyURL string) (*req.Client, error) {
	return getSharedReqClientForContext(ctx, reqClientOptions{
		ProxyURL:    proxyURL,
		Timeout:     30 * time.Second,
		Impersonate: true, // Enable Firefox TLS fingerprint impersonation
	})
}
