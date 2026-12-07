package accounttransport

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

type httpUpstreamTLSProfileContextKey struct{}

// WithHTTPUpstreamTLSProfile attaches the already-resolved account profile to
// a request. The transport boundary consumes it without reloading account or
// database state on the hot path.
func WithHTTPUpstreamTLSProfile(ctx context.Context, profile *tlsfingerprint.Profile) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, httpUpstreamTLSProfileContextKey{}, profile)
}

// HTTPUpstreamTLSProfileFromContext returns the profile attached to a request,
// if any.
func HTTPUpstreamTLSProfileFromContext(ctx context.Context) *tlsfingerprint.Profile {
	if ctx == nil {
		return nil
	}
	profile, _ := ctx.Value(httpUpstreamTLSProfileContextKey{}).(*tlsfingerprint.Profile)
	return profile
}

func WithAccountEgressProxyContext(ctx context.Context, account *domain.Account, proxyURL string, cfg *config.Config) context.Context {
	accountID := int64(0)
	if account != nil {
		accountID = account.ID
	}
	return WithEgressAccountRouteContext(ctx, AccountEgressRoute(account, proxyURL), accountID, cfg)
}

// WithAccountEgressContext exposes the already-loaded account route to
// transport-owned follow-up work, such as asynchronous image URL offloading.
func WithAccountEgressContext(ctx context.Context, account *domain.Account, cfg *config.Config) context.Context {
	return WithAccountEgressProxyContext(ctx, account, "", cfg)
}

func WithEgressRouteContext(ctx context.Context, route platformegress.Route, cfg *config.Config) context.Context {
	return WithEgressAccountRouteContext(ctx, route, 0, cfg)
}

func WithEgressAccountRouteContext(ctx context.Context, route platformegress.Route, accountID int64, cfg *config.Config) context.Context {
	if route.Mode == "" {
		return ctx
	}
	policy := platformegress.Policy{FreeBind: true}
	if cfg != nil {
		policy.IPv6Enabled = cfg.IPv6Egress.IsEnabled()
		policy.FreeBind = cfg.IPv6Egress.FreeBind
	}
	return platformegress.WithContextAccountRoute(ctx, route, policy, accountID)
}

func OpenAIVirtualClientKey(account *domain.Account) string {
	if !codexsimulation.CLevelEnabled() || account == nil || !account.IsOpenAIOAuth() {
		return ""
	}
	key := strings.TrimSpace(account.CodexVirtualClientKey())
	if key == "" || strings.HasPrefix(key, "local:") {
		return ""
	}
	return key
}

func AccountEgressRoute(account *domain.Account, proxyURL string) platformegress.Route {
	if proxyURL != "" {
		return platformegress.ExternalProxyRoute(proxyURL)
	}
	if account == nil {
		return platformegress.DirectRoute(false)
	}
	return account.EgressRoute()
}

func DoAccountHTTPUpstream(upstream ports.HTTPUpstream, req *http.Request, proxyURL string, account *domain.Account) (*http.Response, error) {
	if req != nil {
		if profile := HTTPUpstreamTLSProfileFromContext(req.Context()); profile != nil {
			return DoAccountHTTPUpstreamWithTLS(upstream, req, proxyURL, account, profile)
		}
	}
	concurrency := 0
	if account != nil {
		concurrency = account.Concurrency
	}
	return DoAccountHTTPUpstreamWithConcurrency(upstream, req, proxyURL, account, concurrency)
}

func DoAccountHTTPUpstreamWithConcurrency(upstream ports.HTTPUpstream, req *http.Request, proxyURL string, account *domain.Account, accountConcurrency int) (*http.Response, error) {
	if err := normalizeOllamaOutboundBody(req); err != nil {
		return nil, err
	}

	route := AccountEgressRoute(account, proxyURL)
	accountID := int64(0)
	if account != nil {
		accountID = account.ID
	}
	if routed, ok := upstream.(ports.RoutedHTTPUpstream); ok {
		if virtual, virtualOK := upstream.(ports.VirtualClientRoutedHTTPUpstream); virtualOK {
			if key := OpenAIVirtualClientKey(account); key != "" {
				return virtual.DoRouteWithVirtualClientKey(req, route, accountID, accountConcurrency, key)
			}
		}
		return routed.DoRoute(req, route, accountID, accountConcurrency)
	}
	legacyProxyURL, err := legacyHTTPUpstreamProxyURL(route)
	if err != nil {
		return nil, err
	}
	return upstream.Do(req, legacyProxyURL, accountID, accountConcurrency)
}

func DoAccountHTTPUpstreamWithTLS(upstream ports.HTTPUpstream, req *http.Request, proxyURL string, account *domain.Account, profile *tlsfingerprint.Profile) (*http.Response, error) {
	if err := normalizeOllamaOutboundBody(req); err != nil {
		return nil, err
	}

	route := AccountEgressRoute(account, proxyURL)
	accountID, accountConcurrency := int64(0), 0
	if account != nil {
		accountID, accountConcurrency = account.ID, account.Concurrency
	}
	if routed, ok := upstream.(ports.RoutedHTTPUpstream); ok {
		if virtual, virtualOK := upstream.(ports.VirtualClientRoutedHTTPUpstream); virtualOK {
			if key := OpenAIVirtualClientKey(account); key != "" {
				return virtual.DoWithTLSRouteAndVirtualClientKey(req, route, accountID, accountConcurrency, profile, key)
			}
		}
		return routed.DoWithTLSRoute(req, route, accountID, accountConcurrency, profile)
	}
	legacyProxyURL, err := legacyHTTPUpstreamProxyURL(route)
	if err != nil {
		return nil, err
	}
	return upstream.DoWithTLS(req, legacyProxyURL, accountID, accountConcurrency, profile)
}

func legacyHTTPUpstreamProxyURL(route platformegress.Route) (string, error) {
	if route.Mode == platformegress.ModeIPv6Pool {
		// The production upstream implements RoutedHTTPUpstream and applies the
		// configured policy. Preserve pre-egress test doubles and legacy callers
		// whose zero-value account means inherited direct while the feature is
		// disabled; any explicit or already-bound IPv6 route still fails closed.
		if route.Inherited && route.SourceIPv6 == "" {
			return "", nil
		}
		return "", fmt.Errorf("%w: HTTP upstream does not support IPv6 account routes", platformegress.ErrIPv6Unsupported)
	}
	if err := route.Validate(); err != nil {
		return "", err
	}
	return route.ProxyURL, nil
}
