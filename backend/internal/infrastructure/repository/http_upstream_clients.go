package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

// getClientEntryWithTLS 获取或创建带 TLS 指纹的客户端条目
// TLS 指纹客户端使用独立的缓存键，与普通客户端隔离
func (s *httpUpstreamService) getClientEntryWithTLS(proxyURL string, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile, upstreamProfile accounttransport.HTTPUpstreamProfile, markInFlight bool, enforceLimit bool) (*upstreamClientEntry, error) {
	route := platformegress.DirectRoute(false)
	if strings.TrimSpace(proxyURL) != "" {
		route = platformegress.ExternalProxyRoute(proxyURL)
	}
	return s.getClientEntryWithTLSRoute(route, accountID, accountConcurrency, profile, upstreamProfile, markInFlight, enforceLimit)
}

func (s *httpUpstreamService) getClientEntryWithTLSRoute(route platformegress.Route, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile, upstreamProfile accounttransport.HTTPUpstreamProfile, markInFlight bool, enforceLimit bool) (*upstreamClientEntry, error) {
	return s.getClientEntryWithTLSRouteAndVirtualClientKey(route, accountID, accountConcurrency, profile, upstreamProfile, markInFlight, enforceLimit, "")
}

func (s *httpUpstreamService) getClientEntryWithTLSRouteAndVirtualClientKey(route platformegress.Route, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile, upstreamProfile accounttransport.HTTPUpstreamProfile, markInFlight bool, enforceLimit bool, virtualClientKey string) (*upstreamClientEntry, error) {
	// A TLS profile is part of the upstream identity. Never allow the global
	// proxy-level pool mode to share a fingerprint transport across accounts.
	isolation := config.ConnectionPoolIsolationAccountProxy
	effective, routeKey, proxyKey, parsedProxy, err := s.normalizeEgressRoute(route)
	if err != nil {
		return nil, err
	}
	if effective.Mode == platformegress.ModeIPv6Pool {
		isolation = config.ConnectionPoolIsolationAccountProxy
	}
	settings := s.resolvePoolSettings(isolation, accountConcurrency)
	settings = s.applyProfilePoolSettings(settings, upstreamProfile)
	// TLS 指纹客户端使用独立的缓存键，加 "tls:" 前缀；Profile key 变化时
	// 必须建立新连接，避免旧 ClientHello 继续服务同一账号。
	profileKey := tlsfingerprint.FingerprintKey(profile)
	cacheKey := "tls:" + buildCacheKeyWithVirtualClientKey(isolation, routeKey, accountID, upstreamProtocolModeDefault, virtualClientKey) +
		upstreamProfileCacheKeySuffix(upstreamProfile) + "|fingerprint:" + profileKey
	poolKey := buildPoolKey(settings, upstreamProtocolModeDefault) + ":tls"

	if entry, err := s.lookupPooledClient(cacheKey, isolation, routeKey, poolKey, markInFlight, enforceLimit); entry != nil || err != nil {
		if entry != nil && slog.Default().Enabled(context.Background(), slog.LevelDebug) {
			slog.Debug("tls_fingerprint_reusing_client", "account_id", accountID, "proxy", proxyURLForLog(proxyKey))
		}
		return entry, err
	}

	return s.buildPooledClient(cacheKey, isolation, routeKey, poolKey, effective, markInFlight, enforceLimit, func() (*upstreamClientEntry, error) {
		if slog.Default().Enabled(context.Background(), slog.LevelDebug) {
			slog.Debug("tls_fingerprint_creating_new_client", "account_id", accountID, "proxy", proxyURLForLog(proxyKey))
		}
		transport, err := buildUpstreamTransportWithTLSFingerprintForRoute(
			settings,
			parsedProxy,
			profile,
			effective,
			s.egressPolicy(),
			s.shouldValidateResolvedIP() && parsedProxy == nil,
		)
		if err != nil {
			return nil, fmt.Errorf("build TLS fingerprint transport: %w", err)
		}

		client := &http.Client{Transport: transport, Jar: chatgptCookieJar()}
		client.CheckRedirect = s.redirectChecker

		entry := &upstreamClientEntry{
			client:                client,
			experimentalReqClient: buildCodexExperimentalHTTP2Client(profile, effective, parsedProxy),
			accountID:             accountID,
			virtualClientKey:      virtualClientKey,
			proxyKey:              proxyKey,
			routeKey:              routeKey,
			routeMode:             effective.Mode,
			poolKey:               poolKey,
			tlsProfileKey:         profileKey,
		}
		if entry.experimentalReqClient != nil {
			entry.experimentalReqClient.GetClient().CheckRedirect = s.redirectChecker
			slog.Info("codex_experimental_transport_enabled", "account_id", accountID, "http2_initial_window", codexExperimentalHTTP2InitialWindow, "http2_connection_flow", codexExperimentalHTTP2ConnectionFlow, "http2_max_header_list", codexExperimentalHTTP2MaxHeaders, "profile", profile.Name)
		}
		return entry, nil
	})
}

// acquireClient 获取或创建客户端，并标记为进行中请求
// 用于请求路径，避免在获取后被淘汰
func (s *httpUpstreamService) acquireClient(proxyURL string, accountID int64, accountConcurrency int) (*upstreamClientEntry, error) {
	return s.acquireClientWithProfile(proxyURL, accountID, accountConcurrency, accounttransport.HTTPUpstreamProfileDefault)
}

// acquireClientWithProfile 获取或创建客户端，并按请求 profile 选择协议策略。
func (s *httpUpstreamService) acquireClientWithProfile(proxyURL string, accountID int64, accountConcurrency int, profile accounttransport.HTTPUpstreamProfile) (*upstreamClientEntry, error) {
	return s.getClientEntry(proxyURL, accountID, accountConcurrency, profile, true, true)
}

// getOrCreateClient 获取或创建客户端
// 根据隔离策略和参数决定缓存键，处理代理变更和配置变更
//
// 参数:
//   - proxyURL: 代理地址
//   - accountID: 账户 ID
//   - accountConcurrency: 账户并发限制
//
// 返回:
//   - *upstreamClientEntry: 客户端缓存条目
//
// 隔离策略说明:
//   - proxy: 按代理地址隔离，同一代理共享客户端
//   - account: 按账户隔离，同一账户共享客户端（代理变更时重建）
//   - account_proxy: 按账户+代理组合隔离，最细粒度
func (s *httpUpstreamService) getOrCreateClient(proxyURL string, accountID int64, accountConcurrency int) (*upstreamClientEntry, error) {
	return s.getClientEntry(proxyURL, accountID, accountConcurrency, accounttransport.HTTPUpstreamProfileDefault, false, false)
}

// getClientEntry 获取或创建客户端条目
// markInFlight=true 时会标记进行中请求，用于请求路径防止被淘汰
// enforceLimit=true 时会限制客户端数量，超限且无法淘汰时返回错误
func (s *httpUpstreamService) getClientEntry(proxyURL string, accountID int64, accountConcurrency int, profile accounttransport.HTTPUpstreamProfile, markInFlight bool, enforceLimit bool) (*upstreamClientEntry, error) {
	route := platformegress.DirectRoute(false)
	if strings.TrimSpace(proxyURL) != "" {
		route = platformegress.ExternalProxyRoute(proxyURL)
	}
	return s.getClientEntryRoute(route, accountID, accountConcurrency, profile, markInFlight, enforceLimit)
}

func (s *httpUpstreamService) getClientEntryRoute(route platformegress.Route, accountID int64, accountConcurrency int, profile accounttransport.HTTPUpstreamProfile, markInFlight bool, enforceLimit bool) (*upstreamClientEntry, error) {
	return s.getClientEntryRouteWithVirtualClientKey(route, accountID, accountConcurrency, profile, markInFlight, enforceLimit, "")
}

func (s *httpUpstreamService) getClientEntryRouteWithVirtualClientKey(route platformegress.Route, accountID int64, accountConcurrency int, profile accounttransport.HTTPUpstreamProfile, markInFlight bool, enforceLimit bool, virtualClientKey string) (*upstreamClientEntry, error) {
	// 获取隔离模式
	isolation := s.getIsolationMode()
	effective, routeKey, proxyKey, parsedProxy, err := s.normalizeEgressRoute(route)
	if err != nil {
		return nil, err
	}
	if effective.Mode == platformegress.ModeIPv6Pool {
		isolation = config.ConnectionPoolIsolationAccountProxy
	}
	// 根据请求 profile（例如 OpenAI）选择协议模式
	protocolMode := s.resolveProtocolMode(profile, proxyKey, parsedProxy)
	settings := s.resolvePoolSettings(isolation, accountConcurrency)
	settings = s.applyProfilePoolSettings(settings, profile)
	// 构建缓存键（根据隔离策略不同）
	cacheKey := buildCacheKeyWithVirtualClientKey(isolation, routeKey, accountID, protocolMode, virtualClientKey) + upstreamProfileCacheKeySuffix(profile)
	// 构建连接池配置键（用于检测配置变更）
	poolKey := buildPoolKey(settings, protocolMode)

	if entry, err := s.lookupPooledClient(cacheKey, isolation, routeKey, poolKey, markInFlight, enforceLimit); entry != nil || err != nil {
		return entry, err
	}

	return s.buildPooledClient(cacheKey, isolation, routeKey, poolKey, effective, markInFlight, enforceLimit, func() (*upstreamClientEntry, error) {
		transport, err := buildUpstreamTransportForRoute(settings, parsedProxy, protocolMode, effective, s.egressPolicy())
		if err != nil {
			return nil, fmt.Errorf("build transport: %w", err)
		}
		if s.shouldValidateResolvedIP() && parsedProxy == nil {
			transport.DialContext = validatedUpstreamDialContext(
				transport.DialContext,
				effective.Mode == platformegress.ModeIPv6Pool,
			)
		}
		client := &http.Client{Transport: transport, Jar: chatgptCookieJar()}
		client.CheckRedirect = s.redirectChecker
		entry := &upstreamClientEntry{
			client:           client,
			accountID:        accountID,
			virtualClientKey: virtualClientKey,
			proxyKey:         proxyKey,
			routeKey:         routeKey,
			routeMode:        effective.Mode,
			poolKey:          poolKey,
			protocolMode:     protocolMode,
		}
		return entry, nil
	})
}

// shouldReuseEntry 判断缓存条目是否可复用
// 若代理或连接池配置发生变化，则需要重建客户端
func (s *httpUpstreamService) shouldReuseEntry(entry *upstreamClientEntry, isolation, routeKey, poolKey string) bool {
	if entry == nil {
		return false
	}
	entryRouteKey := entry.routeKey
	if entryRouteKey == "" {
		entryRouteKey = entry.proxyKey
	}
	if (isolation == config.ConnectionPoolIsolationAccount || isolation == config.ConnectionPoolIsolationAccountProxy) && entryRouteKey != routeKey {
		return false
	}
	if entry.poolKey != poolKey {
		return false
	}
	return true
}

// getIsolationMode 获取连接池隔离模式
// 从配置中读取，无效值回退到 account_proxy 模式
//
// 返回:
//   - string: 隔离模式（proxy/account/account_proxy）
func (s *httpUpstreamService) getIsolationMode() string {
	if s.cfg == nil {
		return config.ConnectionPoolIsolationAccountProxy
	}
	mode := strings.ToLower(strings.TrimSpace(s.cfg.Gateway.ConnectionPoolIsolation))
	if mode == "" {
		return config.ConnectionPoolIsolationAccountProxy
	}
	switch mode {
	case config.ConnectionPoolIsolationProxy, config.ConnectionPoolIsolationAccount, config.ConnectionPoolIsolationAccountProxy:
		return mode
	default:
		return config.ConnectionPoolIsolationAccountProxy
	}
}

// maxUpstreamClients 获取最大客户端缓存数量
// 从配置中读取，无效值使用默认值
func (s *httpUpstreamService) maxUpstreamClients() int {
	if s.cfg == nil {
		return defaultMaxUpstreamClients
	}
	if s.cfg.Gateway.MaxUpstreamClients > 0 {
		return s.cfg.Gateway.MaxUpstreamClients
	}
	return defaultMaxUpstreamClients
}

// clientIdleTTL 获取客户端空闲回收阈值
// 从配置中读取，无效值使用默认值
func (s *httpUpstreamService) clientIdleTTL() time.Duration {
	if s.cfg == nil {
		return time.Duration(defaultClientIdleTTLSeconds) * time.Second
	}
	if s.cfg.Gateway.ClientIdleTTLSeconds > 0 {
		return time.Duration(s.cfg.Gateway.ClientIdleTTLSeconds) * time.Second
	}
	return time.Duration(defaultClientIdleTTLSeconds) * time.Second
}

// resolvePoolSettings 解析连接池配置
// 根据隔离策略和账户并发数动态调整连接池参数
//
// 参数:
//   - isolation: 隔离模式
//   - accountConcurrency: 账户并发限制
//
// 返回:
//   - poolSettings: 连接池配置
//
// 说明:
//   - 账户隔离模式下，连接池大小与账户并发数对应
//   - 这确保了单账户不会占用过多连接资源
func (s *httpUpstreamService) resolvePoolSettings(isolation string, accountConcurrency int) poolSettings {
	settings := defaultPoolSettings(s.cfg)
	// 账户隔离模式下，根据账户并发数调整连接池大小
	if (isolation == config.ConnectionPoolIsolationAccount || isolation == config.ConnectionPoolIsolationAccountProxy) && accountConcurrency > 0 {
		settings.maxIdleConns = accountConcurrency
		settings.maxIdleConnsPerHost = accountConcurrency
		settings.maxConnsPerHost = accountConcurrency
	}
	return settings
}

func (s *httpUpstreamService) applyProfilePoolSettings(settings poolSettings, profile accounttransport.HTTPUpstreamProfile) poolSettings {
	if profile != accounttransport.HTTPUpstreamProfileOpenAI && profile != accounttransport.HTTPUpstreamProfileOpenAIStream {
		return settings
	}
	// OpenAI 非流式请求不设置本地响应头超时，避免截断耗时生成。
	settings.responseHeaderTimeout = 0
	if profile == accounttransport.HTTPUpstreamProfileOpenAIStream {
		enabled := true
		seconds := appsettings.DefaultStreamResponseHeaderTimeoutSeconds
		if s != nil && s.settingService != nil {
			enabled = s.settingService.IsStreamResponseHeaderTimeoutDegradationEnabled()
			seconds = s.settingService.GetStreamResponseHeaderTimeoutSeconds()
		}
		if enabled {
			settings.responseHeaderTimeout = time.Duration(seconds) * time.Second
		}
	}
	return settings
}

// buildPoolKey 构建连接池配置键，用于检测连接池配置变更。
func buildPoolKey(settings poolSettings, protocolMode string) string {
	base := fmt.Sprintf(
		"idle:%d|idle_host:%d|max:%d|idle_timeout:%s|header_timeout:%s",
		settings.maxIdleConns,
		settings.maxIdleConnsPerHost,
		settings.maxConnsPerHost,
		settings.idleConnTimeout,
		settings.responseHeaderTimeout,
	)
	if protocolMode == "" || protocolMode == upstreamProtocolModeDefault {
		return base
	}
	return base + "|proto:" + protocolMode
}

// buildCacheKey 构建客户端缓存键
// 根据隔离策略决定缓存键的组成
//
// 参数:
//   - isolation: 隔离模式
//   - proxyKey: 代理标识
//   - accountID: 账户 ID
//
// 返回:
//   - string: 缓存键
//
// 缓存键格式:
//   - proxy 模式: "proxy:{proxyKey}"
//   - account 模式: "account:{accountID}"
//   - account_proxy 模式: "account:{accountID}|proxy:{proxyKey}"
func buildCacheKey(isolation, proxyKey string, accountID int64, protocolMode string) string {
	return buildCacheKeyWithVirtualClientKey(isolation, proxyKey, accountID, protocolMode, "")
}

func buildCacheKeyWithVirtualClientKey(isolation, proxyKey string, accountID int64, protocolMode, virtualClientKey string) string {
	var base string
	virtualClientKey = strings.TrimSpace(virtualClientKey)
	switch isolation {
	case config.ConnectionPoolIsolationAccount:
		if virtualClientKey != "" {
			base = "virtual:" + shortStableKey(virtualClientKey)
		} else {
			base = "account:" + strconv.FormatInt(accountID, 10)
		}
	case config.ConnectionPoolIsolationAccountProxy:
		if virtualClientKey != "" {
			base = "virtual:" + shortStableKey(virtualClientKey) + "|proxy:" + proxyKey
		} else {
			base = "account:" + strconv.FormatInt(accountID, 10) + "|proxy:" + proxyKey
		}
	default:
		base = "proxy:" + proxyKey
	}
	if protocolMode != "" && protocolMode != upstreamProtocolModeDefault {
		base += "|proto:" + protocolMode
	}
	return base
}

func shortStableKey(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:16])
}

func upstreamProfileCacheKeySuffix(profile accounttransport.HTTPUpstreamProfile) string {
	if profile == accounttransport.HTTPUpstreamProfileOpenAIStream {
		return "|profile:" + string(profile)
	}
	return ""
}

// defaultPoolSettings 获取默认连接池配置
// 从全局配置中读取，无效值使用常量默认值
//
// 参数:
//   - cfg: 全局配置
//
// 返回:
//   - poolSettings: 连接池配置
func defaultPoolSettings(cfg *config.Config) poolSettings {
	maxIdleConns := defaultMaxIdleConns
	maxIdleConnsPerHost := defaultMaxIdleConnsPerHost
	maxConnsPerHost := defaultMaxConnsPerHost
	idleConnTimeout := defaultIdleConnTimeout
	responseHeaderTimeout := defaultResponseHeaderTimeout

	if cfg != nil {
		if cfg.Gateway.MaxIdleConns > 0 {
			maxIdleConns = cfg.Gateway.MaxIdleConns
		}
		if cfg.Gateway.MaxIdleConnsPerHost > 0 {
			maxIdleConnsPerHost = cfg.Gateway.MaxIdleConnsPerHost
		}
		if cfg.Gateway.MaxConnsPerHost >= 0 {
			maxConnsPerHost = cfg.Gateway.MaxConnsPerHost
		}
		if cfg.Gateway.IdleConnTimeoutSeconds > 0 {
			idleConnTimeout = time.Duration(cfg.Gateway.IdleConnTimeoutSeconds) * time.Second
		}
		if cfg.Gateway.ResponseHeaderTimeout >= 0 {
			responseHeaderTimeout = time.Duration(cfg.Gateway.ResponseHeaderTimeout) * time.Second
		}
	}

	return poolSettings{
		maxIdleConns:          maxIdleConns,
		maxIdleConnsPerHost:   maxIdleConnsPerHost,
		maxConnsPerHost:       maxConnsPerHost,
		idleConnTimeout:       idleConnTimeout,
		responseHeaderTimeout: responseHeaderTimeout,
	}
}
