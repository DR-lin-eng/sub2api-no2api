package repository

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/proxyurl"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
)

func (s *httpUpstreamService) shouldValidateResolvedIP() bool {
	if s.cfg == nil {
		return false
	}
	return !s.cfg.Security.URLAllowlist.AllowPrivateHosts
}

func (s *httpUpstreamService) validateRequestHost(req *http.Request) error {
	if req == nil || req.URL == nil {
		return errors.New("request url is nil")
	}
	if err := rasp.Current().CheckRequest(req); err != nil {
		return err
	}
	allowHTTP := s.cfg != nil && s.cfg.Security.URLAllowlist.AllowInsecureHTTP
	if _, err := urlvalidator.ValidateURLFormat(req.URL.String(), allowHTTP); err != nil {
		return err
	}
	if !s.shouldValidateResolvedIP() {
		return nil
	}
	host := strings.TrimSpace(req.URL.Hostname())
	if host == "" {
		return errors.New("request host is empty")
	}
	_, err := urlvalidator.ResolvePublicIPs(req.Context(), host)
	return err
}

func validatedUpstreamDialContext(
	base func(context.Context, string, string) (net.Conn, error),
	requireIPv6 bool,
) func(context.Context, string, string) (net.Conn, error) {
	if base == nil {
		base = newUpstreamDialer().DialContext
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := urlvalidator.ResolvePublicIPs(ctx, host)
		if err != nil {
			return nil, err
		}
		var failures []error
		for _, ip := range ips {
			if requireIPv6 && !ip.Is6() {
				continue
			}
			conn, dialErr := base(ctx, network, net.JoinHostPort(ip.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			failures = append(failures, dialErr)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
		if len(failures) == 0 && requireIPv6 {
			return nil, platformegress.ErrIPv6Destination
		}
		if len(failures) == 0 {
			return nil, errors.New("resolved upstream host has no usable addresses")
		}
		return nil, errors.Join(failures...)
	}
}

func (s *httpUpstreamService) redirectChecker(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if req != nil && req.URL != nil && req.URL.Scheme == "http" && len(via) > 0 &&
		via[len(via)-1].URL.Scheme == "https" && (s.cfg == nil || !s.cfg.Security.URLAllowlist.AllowInsecureHTTP) {
		return errors.New("HTTPS to HTTP redirect is not allowed")
	}
	return s.validateRequestHost(req)
}

func (s *httpUpstreamService) egressPolicy() platformegress.Policy {
	policy := platformegress.Policy{FreeBind: true}
	if s != nil && s.cfg != nil {
		policy.IPv6Enabled = s.cfg.IPv6Egress.IsEnabled()
		policy.FreeBind = s.cfg.IPv6Egress.FreeBind
	}
	return policy
}

func (s *httpUpstreamService) normalizeEgressRoute(route platformegress.Route) (platformegress.Route, string, string, *url.URL, error) {
	effective, err := platformegress.ApplyPolicy(route, s.egressPolicy())
	if err != nil {
		return platformegress.Route{}, "", "", nil, err
	}
	switch effective.Mode {
	case platformegress.ModeExternalProxy:
		proxyKey, parsedProxy, err := normalizeProxyURL(effective.ProxyURL)
		return effective, proxyKey, proxyKey, parsedProxy, err
	case platformegress.ModeDirect:
		return effective, directProxyKey, directProxyKey, nil, nil
	case platformegress.ModeIPv6Pool:
		return effective, effective.CacheKey(), directProxyKey, nil, nil
	default:
		return platformegress.Route{}, "", "", nil, fmt.Errorf("unsupported egress mode %q", effective.Mode)
	}
}

// normalizeProxyURL 标准化代理 URL
// 处理空值和解析错误，返回标准化的键和解析后的 URL
//
// 参数:
//   - raw: 原始代理 URL 字符串
//
// 返回:
//   - string: 标准化的代理键（空返回 "direct"）
//   - *url.URL: 解析后的 URL（空返回 nil）
//   - error: 非空代理 URL 解析失败时返回错误（禁止回退到直连）
func normalizeProxyURL(raw string) (string, *url.URL, error) {
	_, parsed, err := proxyurl.Parse(raw)
	if err != nil {
		return "", nil, err
	}
	if parsed == nil {
		return directProxyKey, nil, nil
	}
	// 规范化：小写 scheme/host，去除路径和查询参数
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Path = ""
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.ForceQuery = false
	if hostname := parsed.Hostname(); hostname != "" {
		port := parsed.Port()
		if (parsed.Scheme == "http" && port == "80") || (parsed.Scheme == "https" && port == "443") {
			port = ""
		}
		hostname = strings.ToLower(hostname)
		if port != "" {
			parsed.Host = net.JoinHostPort(hostname, port)
		} else {
			parsed.Host = hostname
		}
	}
	return parsed.String(), parsed, nil
}

func proxyURLForLog(raw string) string {
	if raw == "" || raw == directProxyKey {
		return directProxyKey
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "configured"
	}
	return (&url.URL{Scheme: strings.ToLower(parsed.Scheme), Host: strings.ToLower(parsed.Host)}).String()
}
