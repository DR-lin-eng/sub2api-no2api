package repository

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

func (s *HTTPUpstreamSuite) SetupTest() {
	s.cfg = &config.Config{
		Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{
				AllowPrivateHosts: true,
				AllowInsecureHTTP: true,
			},
		},
	}
}

// newService 创建测试用的 httpUpstreamService 实例
// 返回具体类型以便访问内部状态进行断言
func (s *HTTPUpstreamSuite) newService() *httpUpstreamService {
	up := NewHTTPUpstream(s.cfg, nil)
	svc, ok := up.(*httpUpstreamService)
	require.True(s.T(), ok, "expected *httpUpstreamService")
	return svc
}

// TestDefaultResponseHeaderTimeout 测试默认响应头超时配置
// 验证显式 0 会禁用等待响应头超时
func (s *HTTPUpstreamSuite) TestDefaultResponseHeaderTimeout() {
	svc := s.newService()
	entry := mustGetOrCreateClient(s.T(), svc, "", 0, 0)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.Equal(s.T(), time.Duration(0), transport.ResponseHeaderTimeout, "ResponseHeaderTimeout mismatch")
}

// TestNilConfigResponseHeaderTimeoutFallback 验证 nil 配置使用代码级兜底值。
func (s *HTTPUpstreamSuite) TestNilConfigResponseHeaderTimeoutFallback() {
	up := NewHTTPUpstream(nil, nil)
	svc, ok := up.(*httpUpstreamService)
	require.True(s.T(), ok, "expected *httpUpstreamService")
	entry := mustGetOrCreateClient(s.T(), svc, "", 0, 0)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.Equal(s.T(), 300*time.Second, transport.ResponseHeaderTimeout, "ResponseHeaderTimeout mismatch")
}

// TestCustomResponseHeaderTimeout 测试自定义响应头超时配置
// 验证配置值能正确应用到 Transport
func (s *HTTPUpstreamSuite) TestCustomResponseHeaderTimeout() {
	s.cfg.Gateway = config.GatewayConfig{ResponseHeaderTimeout: 7}
	svc := s.newService()
	entry := mustGetOrCreateClient(s.T(), svc, "", 0, 0)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.Equal(s.T(), 7*time.Second, transport.ResponseHeaderTimeout, "ResponseHeaderTimeout mismatch")
}

// TestGetOrCreateClient_InvalidURLReturnsError 测试无效代理 URL 返回错误
// 验证解析失败时拒绝回退到直连模式
func (s *HTTPUpstreamSuite) TestGetOrCreateClient_InvalidURLReturnsError() {
	svc := s.newService()
	_, err := svc.getClientEntry("://bad-proxy-url", 1, 1, service.HTTPUpstreamProfileDefault, false, false)
	require.Error(s.T(), err, "expected error for invalid proxy URL")
}

func (s *HTTPUpstreamSuite) TestOpenAIProfileDefaultsToHTTP2AndNoHeaderTimeout() {
	s.cfg.Gateway = config.GatewayConfig{
		ResponseHeaderTimeout: 600,
		OpenAIHTTP2: config.GatewayOpenAIHTTP2Config{
			Enabled:                   true,
			AllowProxyFallbackToHTTP1: true,
		},
	}
	svc := s.newService()
	entry, err := svc.getClientEntry("", 1, 1, service.HTTPUpstreamProfileOpenAI, false, false)
	require.NoError(s.T(), err)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.Equal(s.T(), time.Duration(0), transport.ResponseHeaderTimeout, "OpenAI profile should not inherit generic header timeout")
	require.True(s.T(), transport.ForceAttemptHTTP2, "OpenAI profile should prefer HTTP/2")
	require.Equal(s.T(), upstreamProtocolModeOpenAIH2, entry.protocolMode)
}

func (s *HTTPUpstreamSuite) TestOpenAIStreamProfileUsesDefaultHeaderTimeout() {
	s.cfg.Gateway = config.GatewayConfig{
		OpenAIHTTP2: config.GatewayOpenAIHTTP2Config{
			Enabled: true,
		},
	}
	svc := s.newService()
	entry, err := svc.getClientEntry("", 1, 1, service.HTTPUpstreamProfileOpenAIStream, false, false)
	require.NoError(s.T(), err)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.Equal(s.T(), 20*time.Second, transport.ResponseHeaderTimeout)
	require.True(s.T(), transport.ForceAttemptHTTP2)
	require.Equal(s.T(), upstreamProtocolModeOpenAIH2, entry.protocolMode)
}

func (s *HTTPUpstreamSuite) TestOpenAIStreamProfileKeepsSeparateConnectionPool() {
	s.cfg.Gateway = config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationAccountProxy,
		OpenAIHTTP2:             config.GatewayOpenAIHTTP2Config{Enabled: true},
	}
	svc := s.newService()
	nonStream, err := svc.getClientEntry("", 7, 8, service.HTTPUpstreamProfileOpenAI, false, false)
	require.NoError(s.T(), err)
	stream, err := svc.getClientEntry("", 7, 8, service.HTTPUpstreamProfileOpenAIStream, false, false)
	require.NoError(s.T(), err)

	require.NotSame(s.T(), nonStream, stream)
	require.Len(s.T(), svc.clients, 2, "stream and non-stream profiles must not evict each other's pooled connections")
}

func TestOpenAIStreamHeaderTimeoutBoundsConcurrentBlackhole(t *testing.T) {
	const requests = 64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer upstream.Close()

	cfg := &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{AllowPrivateHosts: true, AllowInsecureHTTP: true}}, Gateway: config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationAccountProxy,
		OpenAIHTTP2:             config.GatewayOpenAIHTTP2Config{Enabled: false},
	}}
	svc := newHTTPUpstreamWithStreamTimeout(t, cfg, 1)
	body := bytes.Repeat([]byte("x"), 1024*1024)
	errs := make(chan error, requests)
	startedAt := time.Now()

	var wg sync.WaitGroup
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequest(http.MethodPost, upstream.URL, bytes.NewReader(body))
			if err != nil {
				errs <- err
				return
			}
			req = req.WithContext(service.WithHTTPUpstreamProfile(req.Context(), service.HTTPUpstreamProfileOpenAIStream))
			resp, err := svc.Do(req, "", 9201, requests)
			if resp != nil {
				_ = resp.Body.Close()
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		require.Error(t, err)
		require.Contains(t, err.Error(), "timeout awaiting response headers")
		require.True(t, service.IsOpenAIStreamResponseHeaderTimeout(err))
	}
	require.Less(t, time.Since(startedAt), 3*time.Second, "blackholed streams must not retain all request bodies indefinitely")
}

func (s *HTTPUpstreamSuite) TestOpenAIProfileTLSFingerprintDoesNotInheritGenericHeaderTimeout() {
	s.cfg.Gateway = config.GatewayConfig{
		ResponseHeaderTimeout: 600,
		OpenAIHTTP2: config.GatewayOpenAIHTTP2Config{
			Enabled: true,
		},
	}
	svc := s.newService()
	entry, err := svc.getClientEntryWithTLS("", 1, 1, &tlsfingerprint.Profile{Name: "test"}, service.HTTPUpstreamProfileOpenAI, false, false)
	require.NoError(s.T(), err)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.Equal(s.T(), time.Duration(0), transport.ResponseHeaderTimeout, "OpenAI TLS path should not inherit generic header timeout")
}

func (s *HTTPUpstreamSuite) TestTLSFingerprintProfileWithHTTP2IsPinnedToHTTP1() {
	profile := &tlsfingerprint.Profile{
		Name:          "codex-rustls",
		ALPNProtocols: []string{"h2", "http/1.1"},
	}

	transport, err := buildUpstreamTransportWithTLSFingerprint(poolSettings{}, nil, profile)
	require.NoError(s.T(), err)
	require.False(s.T(), transport.ForceAttemptHTTP2, "uTLS connections cannot be handed to net/http's HTTP/2 adapter")
	require.NotNil(s.T(), transport.TLSNextProto, "TLS fingerprint HTTP/1.1 mode must disable automatic HTTP/2")
}

func (s *HTTPUpstreamSuite) TestTLSFingerprintPoolIsScopedToAccountAndProfile() {
	s.cfg.Gateway = config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationProxy,
	}
	svc := s.newService()
	profileA := &tlsfingerprint.Profile{Name: "profile-a", CipherSuites: []uint16{0x1301}}
	profileB := &tlsfingerprint.Profile{Name: "profile-b", CipherSuites: []uint16{0x1302}}

	first, err := svc.getClientEntryWithTLS("", 101, 1, profileA, service.HTTPUpstreamProfileDefault, false, false)
	require.NoError(s.T(), err)
	sameAccount, err := svc.getClientEntryWithTLS("", 101, 1, profileA, service.HTTPUpstreamProfileDefault, false, false)
	require.NoError(s.T(), err)
	otherAccount, err := svc.getClientEntryWithTLS("", 202, 1, profileA, service.HTTPUpstreamProfileDefault, false, false)
	require.NoError(s.T(), err)
	otherProfile, err := svc.getClientEntryWithTLS("", 101, 1, profileB, service.HTTPUpstreamProfileDefault, false, false)
	require.NoError(s.T(), err)

	require.Same(s.T(), first, sameAccount)
	require.NotSame(s.T(), first, otherAccount)
	require.NotSame(s.T(), first, otherProfile)
	require.NotEmpty(s.T(), first.tlsProfileKey)
	require.Len(s.T(), svc.clients, 3)
}

func (s *HTTPUpstreamSuite) TestOpenAIProfileHTTP2DisabledUsesHTTP1Transport() {
	s.cfg.Gateway = config.GatewayConfig{
		OpenAIHTTP2: config.GatewayOpenAIHTTP2Config{Enabled: false},
	}
	svc := s.newService()
	entry, err := svc.getClientEntry("", 1, 1, service.HTTPUpstreamProfileOpenAI, false, false)
	require.NoError(s.T(), err)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.False(s.T(), transport.ForceAttemptHTTP2, "OpenAI HTTP/2 disabled should not force H2")
	require.NotNil(s.T(), transport.TLSNextProto, "HTTP/1 mode should disable automatic H2 negotiation")
	require.Equal(s.T(), upstreamProtocolModeOpenAIH1, entry.protocolMode)
}

func (s *HTTPUpstreamSuite) TestOpenAIHeaderTimeoutChangeRebuildsClient() {
	s.cfg.Gateway = config.GatewayConfig{
		OpenAIHTTP2: config.GatewayOpenAIHTTP2Config{Enabled: true},
	}
	settingService := service.NewSettingService(newHTTPUpstreamSettingRepo(), s.cfg)
	up := NewHTTPUpstream(s.cfg, settingService)
	svc, ok := up.(*httpUpstreamService)
	require.True(s.T(), ok)
	entry1, err := svc.getClientEntry("", 1, 1, service.HTTPUpstreamProfileOpenAIStream, false, false)
	require.NoError(s.T(), err)

	settings := service.DefaultStreamTimeoutSettings()
	settings.ResponseHeaderTimeoutSeconds = 45
	require.NoError(s.T(), settingService.SetStreamTimeoutSettings(s.T().Context(), settings))
	entry2, err := svc.getClientEntry("", 1, 1, service.HTTPUpstreamProfileOpenAIStream, false, false)
	require.NoError(s.T(), err)
	require.NotSame(s.T(), entry1, entry2, "OpenAI header timeout changes must rebuild cached client")
	transport, ok := entry2.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.Equal(s.T(), 45*time.Second, transport.ResponseHeaderTimeout)

	settings.ResponseHeaderTimeoutDegradationEnabled = false
	require.NoError(s.T(), settingService.SetStreamTimeoutSettings(s.T().Context(), settings))
	entry3, err := svc.getClientEntry("", 1, 1, service.HTTPUpstreamProfileOpenAIStream, false, false)
	require.NoError(s.T(), err)
	require.NotSame(s.T(), entry2, entry3, "disabling OpenAI stream degradation must rebuild the cached client")
	transport, ok = entry3.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.Zero(s.T(), transport.ResponseHeaderTimeout)
}

func (s *HTTPUpstreamSuite) TestOpenAIHTTP2TimeoutDoesNotActivateProxyFallback() {
	s.cfg.Gateway = config.GatewayConfig{
		OpenAIHTTP2: config.GatewayOpenAIHTTP2Config{
			Enabled:                   true,
			AllowProxyFallbackToHTTP1: true,
			FallbackErrorThreshold:    1,
			FallbackWindowSeconds:     60,
			FallbackTTLSeconds:        600,
		},
	}
	svc := s.newService()
	proxyURL := "http://proxy.local:8080"
	svc.recordOpenAIHTTP2Failure(service.HTTPUpstreamProfileOpenAI, upstreamProtocolModeOpenAIH2, proxyURL, errors.New("http2: timeout awaiting response headers"))
	require.False(s.T(), svc.isOpenAIHTTP2FallbackActive(proxyURL), "header timeout should not be treated as H2 compatibility failure")
}

func (s *HTTPUpstreamSuite) TestOpenAIHTTP2ProxyCompatibilityErrorActivatesFallback() {
	s.cfg.Gateway = config.GatewayConfig{
		OpenAIHTTP2: config.GatewayOpenAIHTTP2Config{
			Enabled:                   true,
			AllowProxyFallbackToHTTP1: true,
			FallbackErrorThreshold:    1,
			FallbackWindowSeconds:     60,
			FallbackTTLSeconds:        600,
		},
	}
	svc := s.newService()
	proxyURL := "http://proxy.local:8080"
	svc.recordOpenAIHTTP2Failure(service.HTTPUpstreamProfileOpenAI, upstreamProtocolModeOpenAIH2, proxyURL, errors.New("http2: protocol error"))
	require.True(s.T(), svc.isOpenAIHTTP2FallbackActive(proxyURL))

	entry, err := svc.getClientEntry(proxyURL, 1, 1, service.HTTPUpstreamProfileOpenAI, false, false)
	require.NoError(s.T(), err)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.False(s.T(), transport.ForceAttemptHTTP2)
	require.NotNil(s.T(), transport.TLSNextProto)
	require.Equal(s.T(), upstreamProtocolModeOpenAIH1Fallback, entry.protocolMode)
}

// TestNormalizeProxyURL_Canonicalizes 测试代理 URL 规范化
// 验证等价地址能够映射到同一缓存键
func (s *HTTPUpstreamSuite) TestNormalizeProxyURL_Canonicalizes() {
	key1, _, err1 := normalizeProxyURL("http://proxy.local:8080")
	require.NoError(s.T(), err1)
	key2, _, err2 := normalizeProxyURL("http://proxy.local:8080/")
	require.NoError(s.T(), err2)
	require.Equal(s.T(), key1, key2, "expected normalized proxy keys to match")
}

// TestAcquireClient_OverLimitReturnsError 测试连接池缓存上限保护
// 验证超限且无可淘汰条目时返回错误
func (s *HTTPUpstreamSuite) TestAcquireClient_OverLimitReturnsError() {
	s.cfg.Gateway = config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationAccountProxy,
		MaxUpstreamClients:      1,
	}
	svc := s.newService()
	entry1, err := svc.acquireClient("http://proxy-a:8080", 1, 1)
	require.NoError(s.T(), err, "expected first acquire to succeed")
	require.NotNil(s.T(), entry1, "expected entry")

	entry2, err := svc.acquireClient("http://proxy-b:8080", 2, 1)
	require.Error(s.T(), err, "expected error when cache limit reached")
	require.Nil(s.T(), entry2, "expected nil entry when cache limit reached")
}

// TestDo_WithoutProxy_GoesDirect 测试无代理时直连
// 验证空代理 URL 时请求直接发送到目标服务器
func (s *HTTPUpstreamSuite) TestDo_WithoutProxy_GoesDirect() {
	// 创建模拟上游服务器
	upstream := newLocalTestServer(s.T(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "direct")
	}))
	s.T().Cleanup(upstream.Close)

	up := NewHTTPUpstream(s.cfg, nil)

	req, err := http.NewRequest(http.MethodGet, upstream.URL+"/x", nil)
	require.NoError(s.T(), err, "NewRequest")
	resp, err := up.Do(req, "", 1, 1)
	require.NoError(s.T(), err, "Do")
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	require.Equal(s.T(), "direct", string(b), "unexpected body")
}

// TestDo_WithHTTPProxy_UsesProxy 测试 HTTP 代理功能
// 验证请求通过代理服务器转发，使用绝对 URI 格式
func (s *HTTPUpstreamSuite) TestDo_WithHTTPProxy_UsesProxy() {
	// 用于接收代理请求的通道
	seen := make(chan string, 1)
	// 创建模拟代理服务器
	proxySrv := newLocalTestServer(s.T(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.RequestURI // 记录请求 URI
		_, _ = io.WriteString(w, "proxied")
	}))
	s.T().Cleanup(proxySrv.Close)

	s.cfg.Gateway = config.GatewayConfig{ResponseHeaderTimeout: 1}
	up := NewHTTPUpstream(s.cfg, nil)

	// 发送请求到外部地址，应通过代理
	req, err := http.NewRequest(http.MethodGet, "http://example.com/test", nil)
	require.NoError(s.T(), err, "NewRequest")
	resp, err := up.Do(req, proxySrv.URL, 1, 1)
	require.NoError(s.T(), err, "Do")
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	require.Equal(s.T(), "proxied", string(b), "unexpected body")

	// 验证代理收到的是绝对 URI 格式（HTTP 代理规范要求）
	select {
	case uri := <-seen:
		require.Equal(s.T(), "http://example.com/test", uri, "expected absolute-form request URI")
	default:
		require.Fail(s.T(), "expected proxy to receive request")
	}
}

// TestDo_EmptyProxy_UsesDirect 测试空代理字符串
// 验证空字符串代理等同于直连
func (s *HTTPUpstreamSuite) TestDo_EmptyProxy_UsesDirect() {
	upstream := newLocalTestServer(s.T(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "direct-empty")
	}))
	s.T().Cleanup(upstream.Close)

	up := NewHTTPUpstream(s.cfg, nil)
	req, err := http.NewRequest(http.MethodGet, upstream.URL+"/y", nil)
	require.NoError(s.T(), err, "NewRequest")
	resp, err := up.Do(req, "", 1, 1)
	require.NoError(s.T(), err, "Do with empty proxy")
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	require.Equal(s.T(), "direct-empty", string(b))
}

// TestAccountIsolation_DifferentAccounts 测试账户隔离模式
// 验证不同账户使用独立的连接池
func (s *HTTPUpstreamSuite) TestAccountIsolation_DifferentAccounts() {
	s.cfg.Gateway = config.GatewayConfig{ConnectionPoolIsolation: config.ConnectionPoolIsolationAccount}
	svc := s.newService()
	// 同一代理，不同账户
	entry1 := mustGetOrCreateClient(s.T(), svc, "http://proxy.local:8080", 1, 3)
	entry2 := mustGetOrCreateClient(s.T(), svc, "http://proxy.local:8080", 2, 3)
	require.NotSame(s.T(), entry1, entry2, "不同账号不应共享连接池")
	require.Equal(s.T(), 2, len(svc.clients), "账号隔离应缓存两个客户端")
}

func (s *HTTPUpstreamSuite) TestVirtualClientKeySharesOnlyMatchingOpenAIPrincipalPoolKey() {
	first := buildCacheKeyWithVirtualClientKey(config.ConnectionPoolIsolationAccountProxy, "direct", 101, upstreamProtocolModeDefault, "chatgpt:principal")
	second := buildCacheKeyWithVirtualClientKey(config.ConnectionPoolIsolationAccountProxy, "direct", 202, upstreamProtocolModeDefault, "chatgpt:principal")
	other := buildCacheKeyWithVirtualClientKey(config.ConnectionPoolIsolationAccountProxy, "direct", 202, upstreamProtocolModeDefault, "chatgpt:other")
	local := buildCacheKeyWithVirtualClientKey(config.ConnectionPoolIsolationAccountProxy, "direct", 202, upstreamProtocolModeDefault, "")
	require.Equal(s.T(), first, second, "same virtual principal should retain one socket pool across local failover records")
	require.NotEqual(s.T(), first, other)
	require.Equal(s.T(), "account:202|proxy:direct", local)
}

func (s *HTTPUpstreamSuite) TestVirtualClientRouteRotationEvictsOnlyMatchingPrincipal() {
	oldRoute := platformegress.IPv6PoolRoute("2001:db8::10", 1, 1, false)
	newRoute := platformegress.IPv6PoolRoute("2001:db8::11", 1, 2, false)
	svc := &httpUpstreamService{clients: make(map[string]*upstreamClientEntry)}
	svc.storeClientLocked("shared-old", &upstreamClientEntry{accountID: 101, virtualClientKey: "chatgpt:shared", routeKey: oldRoute.CacheKey(), routeMode: platformegress.ModeIPv6Pool})
	svc.storeClientLocked("other-old", &upstreamClientEntry{accountID: 202, virtualClientKey: "chatgpt:other", routeKey: oldRoute.CacheKey(), routeMode: platformegress.ModeIPv6Pool})
	var retired retiredClients
	svc.evictStaleAccountRoutesLocked(303, "chatgpt:shared", newRoute, &retired)
	retired.close()
	require.NotContains(s.T(), svc.clients, "shared-old")
	require.Contains(s.T(), svc.clients, "other-old")
}

// TestAccountProxyIsolation_DifferentProxy 测试账户+代理组合隔离模式
// 验证同一账户使用不同代理时创建独立连接池
func (s *HTTPUpstreamSuite) TestAccountProxyIsolation_DifferentProxy() {
	s.cfg.Gateway = config.GatewayConfig{ConnectionPoolIsolation: config.ConnectionPoolIsolationAccountProxy}
	svc := s.newService()
	// 同一账户，不同代理
	entry1 := mustGetOrCreateClient(s.T(), svc, "http://proxy-a:8080", 1, 3)
	entry2 := mustGetOrCreateClient(s.T(), svc, "http://proxy-b:8080", 1, 3)
	require.NotSame(s.T(), entry1, entry2, "账号+代理隔离应区分不同代理")
	require.Equal(s.T(), 2, len(svc.clients), "账号+代理隔离应缓存两个客户端")
}

// TestAccountModeProxyChangeClearsPool 测试账户模式下代理变更
// 验证账户切换代理时清理旧连接池，避免复用错误代理
func (s *HTTPUpstreamSuite) TestAccountModeProxyChangeClearsPool() {
	s.cfg.Gateway = config.GatewayConfig{ConnectionPoolIsolation: config.ConnectionPoolIsolationAccount}
	svc := s.newService()
	// 同一账户，先后使用不同代理
	entry1 := mustGetOrCreateClient(s.T(), svc, "http://proxy-a:8080", 1, 3)
	entry2 := mustGetOrCreateClient(s.T(), svc, "http://proxy-b:8080", 1, 3)
	require.NotSame(s.T(), entry1, entry2, "账号切换代理应创建新连接池")
	require.Equal(s.T(), 1, len(svc.clients), "账号模式下应仅保留一个连接池")
	require.False(s.T(), hasEntry(svc, entry1), "旧连接池应被清理")
}

// TestAccountConcurrencyOverridesPoolSettings 测试账户并发数覆盖连接池配置
// 验证账户隔离模式下，连接池大小与账户并发数对应
func (s *HTTPUpstreamSuite) TestAccountConcurrencyOverridesPoolSettings() {
	s.cfg.Gateway = config.GatewayConfig{ConnectionPoolIsolation: config.ConnectionPoolIsolationAccount}
	svc := s.newService()
	// 账户并发数为 12
	entry := mustGetOrCreateClient(s.T(), svc, "", 1, 12)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	// 连接池参数应与并发数一致
	require.Equal(s.T(), 12, transport.MaxConnsPerHost, "MaxConnsPerHost mismatch")
	require.Equal(s.T(), 12, transport.MaxIdleConns, "MaxIdleConns mismatch")
	require.Equal(s.T(), 12, transport.MaxIdleConnsPerHost, "MaxIdleConnsPerHost mismatch")
}

// TestAccountConcurrencyFallbackToDefault 测试账户并发数为 0 时回退到默认配置
// 验证未指定并发数时使用全局配置值
func (s *HTTPUpstreamSuite) TestAccountConcurrencyFallbackToDefault() {
	s.cfg.Gateway = config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationAccount,
		MaxIdleConns:            77,
		MaxIdleConnsPerHost:     55,
		MaxConnsPerHost:         66,
	}
	svc := s.newService()
	// 账户并发数为 0，应使用全局配置
	entry := mustGetOrCreateClient(s.T(), svc, "", 1, 0)
	transport, ok := entry.client.Transport.(*http.Transport)
	require.True(s.T(), ok, "expected *http.Transport")
	require.Equal(s.T(), 66, transport.MaxConnsPerHost, "MaxConnsPerHost fallback mismatch")
	require.Equal(s.T(), 77, transport.MaxIdleConns, "MaxIdleConns fallback mismatch")
	require.Equal(s.T(), 55, transport.MaxIdleConnsPerHost, "MaxIdleConnsPerHost fallback mismatch")
}

// TestEvictOverLimitRemovesOldestIdle 测试超出数量限制时的 LRU 淘汰
// 验证优先淘汰最久未使用的空闲客户端
func (s *HTTPUpstreamSuite) TestEvictOverLimitRemovesOldestIdle() {
	s.cfg.Gateway = config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationAccountProxy,
		MaxUpstreamClients:      2, // 最多缓存 2 个客户端
	}
	svc := s.newService()
	// 创建两个客户端，设置不同的最后使用时间
	entry1 := mustGetOrCreateClient(s.T(), svc, "http://proxy-a:8080", 1, 1)
	entry2 := mustGetOrCreateClient(s.T(), svc, "http://proxy-b:8080", 2, 1)
	entry1.lastUsed = time.Now().Add(-2 * time.Hour).UnixNano() // 最久
	entry2.lastUsed = time.Now().Add(-time.Hour).UnixNano()
	// 创建第三个客户端，触发淘汰
	_ = mustGetOrCreateClient(s.T(), svc, "http://proxy-c:8080", 3, 1)

	require.LessOrEqual(s.T(), len(svc.clients), 2, "应保持在缓存上限内")
	require.False(s.T(), hasEntry(svc, entry1), "最久未使用的连接池应被清理")
}

// TestIdleTTLDoesNotEvictActive 测试活跃请求保护
// 验证有进行中请求的客户端不会被空闲超时淘汰
func (s *HTTPUpstreamSuite) TestIdleTTLDoesNotEvictActive() {
	s.cfg.Gateway = config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationAccount,
		ClientIdleTTLSeconds:    1, // 1 秒空闲超时
	}
	svc := s.newService()
	entry1, err := svc.acquireClient("", 1, 1)
	require.NoError(s.T(), err)
	defer svc.releaseClient(entry1)
	entry1.lastUsed = time.Now().Add(-2 * time.Minute).UnixNano()
	// 创建新客户端，触发淘汰检查
	_, _ = svc.getOrCreateClient("", 2, 1)

	require.True(s.T(), hasEntry(svc, entry1), "有活跃请求时不应回收")
}

// TestHTTPUpstreamSuite 运行测试套件
func TestHTTPUpstreamSuite(t *testing.T) {
	suite.Run(t, new(HTTPUpstreamSuite))
}

// mustGetOrCreateClient 测试辅助函数，调用 getOrCreateClient 并断言无错误
func mustGetOrCreateClient(t *testing.T, svc *httpUpstreamService, proxyURL string, accountID int64, concurrency int) *upstreamClientEntry {
	t.Helper()
	entry, err := svc.getOrCreateClient(proxyURL, accountID, concurrency)
	require.NoError(t, err, "getOrCreateClient(%q, %d, %d)", proxyURL, accountID, concurrency)
	return entry
}

// hasEntry 检查客户端是否存在于缓存中
// 辅助函数，用于验证淘汰逻辑
func hasEntry(svc *httpUpstreamService, target *upstreamClientEntry) bool {
	for _, entry := range svc.clients {
		if entry == target {
			return true
		}
	}
	return false
}

var benchmarkGrokFallbackClient *http.Client

func BenchmarkHTTPClientWithGrokAccessDeniedFallback(b *testing.B) {
	entry := &upstreamClientEntry{client: &http.Client{Transport: http.DefaultTransport}}
	req, err := http.NewRequest(http.MethodPost, "https://api.example.com/v1/responses", strings.NewReader(`{"model":"test"}`))
	require.NoError(b, err)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		benchmarkGrokFallbackClient = entry.clientForRequest(req)
	}
}

func BenchmarkHTTPClientWithGrokAccessDeniedFallbackGrokSteadyState(b *testing.B) {
	entry := &upstreamClientEntry{client: &http.Client{Transport: http.DefaultTransport}}
	req, err := http.NewRequest(http.MethodPost, "https://cli-chat-proxy.grok.com/v1/responses", strings.NewReader(`{"model":"grok-4.5"}`))
	require.NoError(b, err)
	req.Header.Set("Authorization", "Bearer oauth-token")
	req.Header.Set("X-XAI-Token-Auth", "xai-grok-cli")
	benchmarkGrokFallbackClient = entry.clientForRequest(req)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		benchmarkGrokFallbackClient = entry.clientForRequest(req)
	}
}

type poolLockObserver struct {
	http.RoundTripper
	pool     *httpUpstreamService
	unlocked bool
}

func (o *poolLockObserver) CloseIdleConnections() {
	if o.pool.mu.TryLock() {
		o.unlocked = true
		o.pool.mu.Unlock()
	}
}

func TestHTTPUpstreamConcurrentMissAndClose(t *testing.T) {
	for _, tls := range []bool{false, true} {
		pool, ok := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{MaxUpstreamClients: 1}}, nil).(*httpUpstreamService)
		require.True(t, ok)
		entries := make(chan *upstreamClientEntry, 32)
		for range cap(entries) {
			go func() {
				var entry *upstreamClientEntry
				var err error
				if tls {
					entry, err = pool.getClientEntryWithTLS("", 1, 1, &tlsfingerprint.Profile{Name: "same"}, service.HTTPUpstreamProfileDefault, true, true)
				} else {
					entry, err = pool.acquireClient("", 1, 1)
				}
				if err != nil {
					t.Error(err)
				}
				entries <- entry
			}()
		}
		first := <-entries
		require.NotNil(t, first)
		for j := 1; j < cap(entries); j++ {
			require.Same(t, first, <-entries)
		}
		require.EqualValues(t, cap(entries), first.inFlight.Load())
		_, err := pool.acquireClient("", 2, 1)
		require.ErrorIs(t, err, errUpstreamClientLimitReached)
		require.Empty(t, pool.idleClients)
		for range cap(entries) {
			pool.releaseClient(first)
		}
		require.Len(t, pool.idleClients, 1)
		observer := &poolLockObserver{pool: pool}
		first.client.Transport = observer
		_, err = pool.acquireClient("", 2, 1)
		require.NoError(t, err)
		require.True(t, observer.unlocked)
		require.NotContains(t, pool.accountClients, int64(1))
		require.Len(t, pool.clients, 1)
		require.Empty(t, pool.idleClients)
	}
}

func TestHTTPUpstreamAgeHeapRefreshAndBusyRoot(t *testing.T) {
	p, ok := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{MaxUpstreamClients: 3}}, nil).(*httpUpstreamService)
	require.True(t, ok)
	first, err := p.acquireClient("", 1, 1)
	require.NoError(t, err)
	second := mustGetOrCreateClient(t, p, "", 2, 1)
	third := mustGetOrCreateClient(t, p, "", 3, 1)
	hit, err := p.acquireClient("", 2, 1)
	require.NoError(t, err)
	require.Same(t, second, hit)
	p.releaseClient(hit)
	next, err := p.acquireClient("", 4, 1)
	require.NoError(t, err)
	require.True(t, hasEntry(p, first))
	require.True(t, hasEntry(p, second))
	require.False(t, hasEntry(p, third))
	require.True(t, hasEntry(p, next))
	require.Len(t, p.idleClients, 1)
	for n, entry := range p.idleClients {
		require.Equal(t, n, entry.heapIndex)
		require.Same(t, entry, p.clients[entry.cacheKey])
	}
}

func TestHTTPUpstreamFullyBusyBound(t *testing.T) {
	p, ok := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{MaxUpstreamClients: 100}}, nil).(*httpUpstreamService)
	require.True(t, ok)
	var last *upstreamClientEntry
	for n := range 100 {
		e, err := p.acquireClient("", int64(n+1), 1)
		require.NoError(t, err)
		last = e
	}
	_, err := p.acquireClient("", 101, 1)
	require.ErrorIs(t, err, errUpstreamClientLimitReached)
	require.Len(t, p.clients, 100)
	require.Empty(t, p.idleClients)
	p.releaseClient(last)
	require.Len(t, p.idleClients, 1)
	_, err = p.acquireClient("", 101, 1)
	require.NoError(t, err)
	require.False(t, hasEntry(p, last))
	require.Len(t, p.clients, 100)
	require.Empty(t, p.idleClients)
}

func TestHTTPUpstreamDetachedReleaseDoesNotReindexOldClient(t *testing.T) {
	pool, ok := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationAccount,
		MaxUpstreamClients:      1,
	}}, nil).(*httpUpstreamService)
	require.True(t, ok)
	old, err := pool.acquireClient("http://old.test:8080", 7, 1)
	require.NoError(t, err)
	next, err := pool.acquireClient("http://new.test:8080", 7, 1)
	require.NoError(t, err)
	require.NotSame(t, old, next)
	require.Equal(t, old.cacheKey, next.cacheKey)
	pool.releaseClient(old)
	require.Empty(t, pool.idleClients)
	require.Same(t, next, pool.clients[next.cacheKey])
	_, err = pool.acquireClient("", 8, 1)
	require.ErrorIs(t, err, errUpstreamClientLimitReached)
	pool.releaseClient(next)
	require.Len(t, pool.idleClients, 1)
	require.Same(t, next, pool.idleClients[0])
}

func TestHTTPUpstreamIdleIndexConcurrentTransitions(t *testing.T) {
	pool, ok := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationAccountProxy,
		MaxUpstreamClients:      8,
	}}, nil).(*httpUpstreamService)
	require.True(t, ok)
	var wg sync.WaitGroup
	for worker := range 16 {
		wg.Go(func() {
			for n := range 500 {
				id := int64(1 + (n+worker)%12)
				if n%2 == 0 {
					id = 1
				}
				entry, err := pool.acquireClient("", id, 1)
				if errors.Is(err, errUpstreamClientLimitReached) {
					continue
				}
				if err != nil {
					t.Error(err)
					return
				}
				if entry.inFlight.Load() <= 0 {
					t.Error("acquired a client without a live reference")
				}
				pool.releaseClient(entry)
			}
		})
	}
	wg.Wait()
	require.Len(t, pool.idleClients, len(pool.clients))
	require.LessOrEqual(t, len(pool.clients), 8)
	for i, entry := range pool.idleClients {
		require.Zero(t, entry.inFlight.Load())
		require.Equal(t, i, entry.heapIndex)
		require.Same(t, pool.clients[entry.cacheKey], entry)
		if i > 0 {
			require.LessOrEqual(t, pool.idleClients[(i-1)/2].lastUsed, entry.lastUsed)
		}
	}
}
