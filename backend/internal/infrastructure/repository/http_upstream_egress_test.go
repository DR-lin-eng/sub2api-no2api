package repository

import (
	"net/http"

	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/stretchr/testify/require"
)

func (s *HTTPUpstreamSuite) TestIPv6RouteRotationEvictsOnlyStaleAccountRoutes() {
	svc := s.newService()
	oldRoute := platformegress.IPv6PoolRoute("2001:db8::10", 1, 1, false)
	newRoute := platformegress.IPv6PoolRoute("2001:db8::11", 1, 2, false)
	otherAccountRoute := platformegress.IPv6PoolRoute("2001:db8::20", 1, 1, false)
	svc.storeClientLocked("old", &upstreamClientEntry{client: &http.Client{}, accountID: 7, routeKey: oldRoute.CacheKey(), routeMode: oldRoute.Mode})
	svc.storeClientLocked("other", &upstreamClientEntry{client: &http.Client{}, accountID: 8, routeKey: otherAccountRoute.CacheKey(), routeMode: otherAccountRoute.Mode})

	var retired retiredClients
	svc.evictStaleAccountRoutesLocked(7, "", newRoute, &retired)
	retired.close()

	require.NotContains(s.T(), svc.clients, "old")
	require.Contains(s.T(), svc.clients, "other")
}

func (s *HTTPUpstreamSuite) TestTraditionalAccountProxyRoutesRemainCached() {
	svc := s.newService()
	first := platformegress.ExternalProxyRoute("http://proxy-a:8080")
	second := platformegress.ExternalProxyRoute("http://proxy-b:8080")
	svc.storeClientLocked("first", &upstreamClientEntry{client: &http.Client{}, accountID: 9, routeKey: first.CacheKey(), routeMode: first.Mode})

	var retired retiredClients
	svc.evictStaleAccountRoutesLocked(9, "", second, &retired)
	retired.close()

	require.Contains(s.T(), svc.clients, "first")
}

func (s *HTTPUpstreamSuite) TestLeavingIPv6RouteEvictsItsIdlePool() {
	svc := s.newService()
	oldRoute := platformegress.IPv6PoolRoute("2001:db8::10", 1, 3, false)
	svc.storeClientLocked("old", &upstreamClientEntry{client: &http.Client{}, accountID: 10, routeKey: oldRoute.CacheKey(), routeMode: oldRoute.Mode})

	var retired retiredClients
	svc.evictStaleAccountRoutesLocked(10, "", platformegress.ExternalProxyRoute("http://proxy.local:8080"), &retired)
	retired.close()

	require.NotContains(s.T(), svc.clients, "old")
}
