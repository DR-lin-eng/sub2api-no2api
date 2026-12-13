package repository

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/chatgptcookies"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	req "github.com/imroc/req/v3"
)

// 默认配置常量
// 这些值在配置文件未指定时作为回退默认值使用
const (
	// directProxyKey: 无代理时的缓存键标识
	directProxyKey = "direct"
	// defaultMaxIdleConns: 默认最大空闲连接总数
	// HTTP/2 场景下，单连接可多路复用，240 足以支撑高并发
	defaultMaxIdleConns = 240
	// defaultMaxIdleConnsPerHost: 默认每主机最大空闲连接数
	defaultMaxIdleConnsPerHost = 120
	// defaultMaxConnsPerHost: 默认每主机最大连接数（含活跃连接）
	// 达到上限后新请求会等待，而非无限创建连接
	defaultMaxConnsPerHost = 240
	// defaultIdleConnTimeout: 默认空闲连接超时时间（90秒）
	// 超时后连接会被关闭，释放系统资源（建议小于上游 LB 超时）
	defaultIdleConnTimeout = 90 * time.Second
	// defaultResponseHeaderTimeout: 默认等待响应头超时时间（5分钟）
	// LLM 请求可能排队较久，需要较长超时
	defaultResponseHeaderTimeout       = 300 * time.Second
	defaultUpstreamDialTimeout         = 10 * time.Second
	defaultUpstreamDialKeepAlive       = 30 * time.Second
	defaultUpstreamTLSHandshakeTimeout = 10 * time.Second
	// defaultMaxUpstreamClients: 默认最大客户端缓存数量
	// 超出后会淘汰最久未使用的客户端
	defaultMaxUpstreamClients = 5000
	// defaultClientIdleTTLSeconds: 默认客户端空闲回收阈值（15分钟）
	defaultClientIdleTTLSeconds = 900
	// OpenAI HTTP/2 代理回退策略默认值
	defaultOpenAIHTTP2FallbackErrorThreshold = 2
	defaultOpenAIHTTP2FallbackWindow         = 60 * time.Second
	defaultOpenAIHTTP2FallbackTTL            = 10 * time.Minute
	openAIHTTP2FallbackMaxEntries            = 1024
	openAIHTTP2FallbackStateIdleTTL          = 20 * time.Minute
	// OpenAI HTTP/2 连接健康探测：Codex 上游改走 HTTP/2 后，池化连接被代理/NAT
	// 静默掐断会成为“死连接”（两端都以为存活），请求落上去会挂到 TCP 重传超时
	// （分钟级）。Go 的 http2.Transport 默认 ReadIdleTimeout=0（不发健康 PING），
	// 无法检测。启用主动 PING 探测：连接空闲 ReadIdleTimeout 后发 PING，PingTimeout
	// 内无响应即判定死连接并关闭，从源头避免请求挂在死连接上。
	openAIHTTP2ReadIdleTimeout = 15 * time.Second
	openAIHTTP2PingTimeout     = 15 * time.Second
	// Plugin-derived HTTP/2 values are isolated behind the experimental
	// transport switch and are used only by the req/v3 adapter.
	codexExperimentalHTTP2InitialWindow  uint32 = 2_097_152
	codexExperimentalHTTP2ConnectionFlow uint32 = 5_177_345
	codexExperimentalHTTP2MaxHeaders     uint32 = 16_384

	// The Grok CLI proxy rejects requests that do not identify a supported
	// client version. Keep a known-good stable version in the binary while
	// allowing operators to bump it without waiting for a Sub2API release.
	grokCLIProxyHost      = "cli-chat-proxy.grok.com"
	grokOfficialAPIHost   = "api.x.ai"
	grokTokenAuthHeader   = "X-Xai-Token-Auth"
	grokFallbackBodyLimit = 64 << 10
)

const (
	upstreamProtocolModeDefault          = "default"
	upstreamProtocolModeOpenAIH1         = "openai_h1"
	upstreamProtocolModeOpenAIH2         = "openai_h2"
	upstreamProtocolModeOpenAIH1Fallback = "openai_h1_fallback"
)

var errUpstreamClientLimitReached = errors.New("upstream client cache limit reached")

// poolSettings 连接池配置参数
// 封装 Transport 所需的各项连接池参数
type poolSettings struct {
	maxIdleConns          int           // 最大空闲连接总数
	maxIdleConnsPerHost   int           // 每主机最大空闲连接数
	maxConnsPerHost       int           // 每主机最大连接数（含活跃）
	idleConnTimeout       time.Duration // 空闲连接超时时间
	responseHeaderTimeout time.Duration // 等待响应头超时时间
}

func chatgptCookieJar() http.CookieJar {
	if !codexsimulation.CLevelEnabled() {
		return nil
	}
	return chatgptcookies.NewJar()
}

// upstreamClientEntry 上游客户端缓存条目
// 记录客户端实例及其元数据，用于连接池管理和淘汰策略
type upstreamClientEntry struct {
	cacheKey  string
	heapIndex int

	client                 *http.Client // HTTP 客户端实例
	experimentalReqClient  *req.Client  // plugin-derived experimental HTTP/2 client
	grokFallbackClient     *http.Client
	grokFallbackClientOnce sync.Once
	proxyKey               string       // 代理标识（用于检测代理变更）
	routeKey               string       // 完整出口标识（含 IPv6 地址和绑定版本）
	poolKey                string       // 连接池配置标识（用于检测配置变更）
	protocolMode           string       // 协议模式（default/openai_h1/openai_h2/openai_h1_fallback）
	tlsProfileKey          string       // TLS 指纹 Profile 身份（仅 TLS 客户端使用）
	lastUsed               int64        // 最后使用时间戳（纳秒），用于 LRU 淘汰
	inFlight               atomic.Int64 // 活跃引用数，过零时同步空闲索引
	accountID              int64        // 用于绑定轮换时淘汰同账号的旧出口连接
	virtualClientKey       string       // 非本地 OAuth principal 的共享池 namespace
	routeMode              platformegress.Mode
}

// httpUpstreamService 通用 HTTP 上游服务
// 用于向任意 HTTP API（Claude、OpenAI 等）发送请求，支持可选代理
//
// 架构设计：
// - 根据隔离策略（proxy/account/account_proxy）缓存客户端实例
// - 每个客户端拥有独立的 Transport 连接池
// - 支持 LRU + 空闲时间双重淘汰策略
//
// 性能优化：
// 1. 根据隔离策略缓存客户端实例，避免频繁创建 http.Client
// 2. 复用 Transport 连接池，减少 TCP 握手和 TLS 协商开销
// 3. 支持账号级隔离与空闲回收，降低连接层关联风险
// 4. 达到最大连接数后等待可用连接，而非无限创建
// 5. 仅回收空闲客户端，避免中断活跃请求
// 6. HTTP/2 多路复用，连接上限不等于并发请求上限
// 7. 代理变更时清空旧连接池，避免复用错误代理
// 8. 账号并发数与连接池上限对应（账号隔离策略下）
type httpUpstreamService struct {
	cfg            *config.Config                  // 全局配置
	settingService *appsettings.SettingService     // 数据库系统设置（运行时热更新）
	mu             sync.RWMutex                    // 保护客户端和空闲索引
	clients        map[string]*upstreamClientEntry // 客户端缓存池，key 由隔离策略决定
	buildLocks     [64]sync.Mutex
	// Pool writers have exclusive access. Readers take idleMu only for
	// heap transitions, always after mu.RLock and never in reverse order.
	idleMu         sync.Mutex
	idleClients    idleClientHeap
	accountClients map[int64]map[string]struct{}
	virtualClients map[string]map[string]struct{}
	// OpenAI 走 HTTP/HTTPS 代理时的 H2->H1 回退状态（key=标准化 proxyKey）
	openAIHTTP2FallbackMu sync.Mutex
	openAIHTTP2Fallbacks  map[string]*openAIHTTP2FallbackState
	experimentalDiagMu    sync.Mutex
	experimentalDiagLast  time.Time
}

// NewHTTPUpstream 创建通用 HTTP 上游服务
// 使用配置中的连接池参数构建 Transport
//
// 参数:
//   - cfg: 全局配置，包含连接池参数和隔离策略
//
// 返回:
//   - ports.HTTPUpstream 接口实现
func NewHTTPUpstream(cfg *config.Config, settingService *appsettings.SettingService) ports.HTTPUpstream {
	configureUpstreamDeadPeer(cfg)
	return &httpUpstreamService{
		cfg:                  cfg,
		settingService:       settingService,
		clients:              make(map[string]*upstreamClientEntry),
		accountClients:       make(map[int64]map[string]struct{}),
		virtualClients:       make(map[string]map[string]struct{}),
		openAIHTTP2Fallbacks: make(map[string]*openAIHTTP2FallbackState),
	}
}

// Do 执行 HTTP 请求
// 根据隔离策略获取或创建客户端，并跟踪请求生命周期
//
// 参数:
//   - req: HTTP 请求对象
//   - proxyURL: 代理地址，空字符串表示直连
//   - accountID: 账户 ID，用于账户级隔离
//   - accountConcurrency: 账户并发限制，用于动态调整连接池大小
//
// 返回:
//   - *http.Response: HTTP 响应（Body 已包装，关闭时自动更新计数）
//   - error: 请求错误
//
// 注意:
//   - 调用方必须关闭 resp.Body，否则会导致 inFlight 计数泄漏
//   - inFlight > 0 的客户端不会被淘汰，确保活跃请求不被中断
func (s *httpUpstreamService) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	route := platformegress.DirectRoute(false)
	if strings.TrimSpace(proxyURL) != "" {
		route = platformegress.ExternalProxyRoute(proxyURL)
	}
	return s.DoRoute(req, route, accountID, accountConcurrency)
}

func (s *httpUpstreamService) DoRoute(req *http.Request, route platformegress.Route, accountID int64, accountConcurrency int) (*http.Response, error) {
	return s.doRouteWithVirtualClientKey(req, route, accountID, accountConcurrency, "")
}

func (s *httpUpstreamService) DoRouteWithVirtualClientKey(req *http.Request, route platformegress.Route, accountID int64, accountConcurrency int, virtualClientKey string) (*http.Response, error) {
	return s.doRouteWithVirtualClientKey(req, route, accountID, accountConcurrency, virtualClientKey)
}

func (s *httpUpstreamService) doTrustedRouteWithVirtualClientKey(req *http.Request, route platformegress.Route, accountID int64, accountConcurrency int, virtualClientKey string) (*http.Response, error) {
	applyGrokCLIProxyHeaders(req)
	if err := s.validateRequestHost(req); err != nil {
		return nil, err
	}
	profile := accounttransport.HTTPUpstreamProfileDefault
	if req != nil {
		profile = accounttransport.HTTPUpstreamProfileFromContext(req.Context())
	}

	// 获取或创建对应的客户端，并标记请求占用
	entry, err := s.getClientEntryRouteWithVirtualClientKey(route, accountID, accountConcurrency, profile, true, true, virtualClientKey)
	if err != nil {
		return nil, err
	}

	// 执行请求
	var resp *http.Response
	if entry.experimentalReqClient != nil {
		applyCodexExperimentalHeaderOrder(req)
		req = s.gzipUpstreamRequestBody(req)
		resp, err = doUpstreamRequest(experimentalHTTPClientForRequest(entry.experimentalReqClient, req), req)
	} else {
		client := s.httpClientWithGzip(entry.clientForRequest(req))
		resp, err = doUpstreamRequest(client, req)
	}
	if err != nil {
		if profile == accounttransport.HTTPUpstreamProfileOpenAIStream {
			err = accounttransport.WrapOpenAIStreamResponseHeaderTimeout(err)
		}
		s.recordOpenAIHTTP2Failure(profile, entry.protocolMode, entry.proxyKey, err)
		// 请求失败，立即减少计数
		s.releaseClient(entry)
		return nil, err
	}
	s.recordOpenAIHTTP2Success(profile, entry.protocolMode, entry.proxyKey)

	// 包装响应体，在关闭时自动减少计数并更新时间戳
	// 这确保了流式响应（如 SSE）在完全读取前不会被淘汰
	resp.Body = wrapTrackedBody(resp.Body, func() {
		s.releaseClient(entry)
	})

	return resp, nil
}

// DoWithTLS 执行带 TLS 指纹伪装的 HTTP 请求
//
// profile 为 nil 时不启用 TLS 指纹，行为与 Do 方法相同。
// profile 非 nil 时使用指定的 Profile 进行 TLS 指纹伪装。
func (s *httpUpstreamService) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	route := platformegress.DirectRoute(false)
	if strings.TrimSpace(proxyURL) != "" {
		route = platformegress.ExternalProxyRoute(proxyURL)
	}
	return s.DoWithTLSRoute(req, route, accountID, accountConcurrency, profile)
}

func (s *httpUpstreamService) DoWithTLSRoute(req *http.Request, route platformegress.Route, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	return s.doWithTLSRouteAndVirtualClientKey(req, route, accountID, accountConcurrency, profile, "")
}

func (s *httpUpstreamService) DoWithTLSRouteAndVirtualClientKey(req *http.Request, route platformegress.Route, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile, virtualClientKey string) (*http.Response, error) {
	return s.doWithTLSRouteAndVirtualClientKey(req, route, accountID, accountConcurrency, profile, virtualClientKey)
}

func (s *httpUpstreamService) doTrustedWithTLSRouteAndVirtualClientKey(req *http.Request, route platformegress.Route, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile, virtualClientKey string) (*http.Response, error) {
	if profile == nil {
		return s.doRouteWithVirtualClientKey(req, route, accountID, accountConcurrency, virtualClientKey)
	}
	// Plain HTTP has no TLS handshake to fingerprint. Reuse the normal transport
	// so a configured HTTP or SOCKS proxy is not bypassed.
	if req != nil && req.URL != nil && strings.EqualFold(req.URL.Scheme, "http") {
		return s.doRouteWithVirtualClientKey(req, route, accountID, accountConcurrency, virtualClientKey)
	}
	applyGrokCLIProxyHeaders(req)
	upstreamProfile := accounttransport.HTTPUpstreamProfileDefault
	if req != nil {
		upstreamProfile = accounttransport.HTTPUpstreamProfileFromContext(req.Context())
	}

	targetHost := ""
	if req != nil && req.URL != nil {
		targetHost = req.URL.Host
	}
	proxyInfo := string(route.Mode)
	if route.Mode == platformegress.ModeExternalProxy {
		proxyInfo = proxyURLForLog(route.ProxyURL)
	}
	slog.Debug("tls_fingerprint_enabled", "account_id", accountID, "target", targetHost, "proxy", proxyInfo, "profile", profile.Name)

	if err := s.validateRequestHost(req); err != nil {
		return nil, err
	}

	entry, err := s.getClientEntryWithTLSRouteAndVirtualClientKey(route, accountID, accountConcurrency, profile, upstreamProfile, true, true, virtualClientKey)
	if err != nil {
		slog.Debug("tls_fingerprint_acquire_client_failed", "account_id", accountID)
		return nil, err
	}
	experimental := entry.experimentalReqClient != nil
	defer func() {
		if experimental {
			s.writeCodexExperimentalDiagnostic(req, accountID, profile)
		}
	}()

	var resp *http.Response
	if entry.experimentalReqClient != nil {
		applyCodexExperimentalHeaderOrder(req)
		req = s.gzipUpstreamRequestBody(req)
		resp, err = doUpstreamRequest(experimentalHTTPClientForRequest(entry.experimentalReqClient, req), req)
	} else {
		client := s.httpClientWithGzip(entry.clientForRequest(req))
		resp, err = doUpstreamRequest(client, req)
	}
	if err != nil {
		if upstreamProfile == accounttransport.HTTPUpstreamProfileOpenAIStream {
			err = accounttransport.WrapOpenAIStreamResponseHeaderTimeout(err)
		}
		s.releaseClient(entry)
		slog.Debug("tls_fingerprint_request_failed", "account_id", accountID)
		return nil, err
	}

	resp.Body = wrapTrackedBody(resp.Body, func() {
		s.releaseClient(entry)
	})

	return resp, nil
}
