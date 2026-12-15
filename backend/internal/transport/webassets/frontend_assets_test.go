//go:build embed

package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type deliveryFixture struct {
	SiteName string `json:"site_name"`
	Content  string `json:"home_content"`
	SiteLogo string `json:"site_logo"`
	assets   domain.FrontendAssets
}

func (f *deliveryFixture) FrontendAssetSettings() domain.FrontendAssets { return f.assets }

func deliveryHarness(t *testing.T) (*FrontendServer, *deliveryFixture, *gin.Engine) {
	t.Helper()
	return deliveryHarnessWithPolicy(t, "")
}

func deliveryHarnessWithPolicy(t *testing.T, policy string) (*FrontendServer, *deliveryFixture, *gin.Engine) {
	t.Helper()
	data := &deliveryFixture{SiteName: "Test & <demo>", Content: `/assets/keep.js </script>`, SiteLogo: "/assets/logo-original.svg", assets: domain.FrontendAssets{Enabled: true, ChinaOrigin: "https://cn.example.org", GlobalOrigin: "https://docs.example.org", UnknownRegion: "local"}}
	s, err := NewFrontendServer(&mockSettingsProvider{settings: data})
	require.NoError(t, err)
	s.overrideDir = t.TempDir()
	s.delivery.probe = func(context.Context, string, string) bool { return true }
	resolver, err := ip.NewResolver([]string{"192.0.2.1/32"})
	require.NoError(t, err)
	engine := gin.New()
	engine.Use(resolver.Middleware(), middleware.SecurityHeaders(config.CSPConfig{Enabled: true, Policy: policy}, nil), s.Middleware())
	return s, data, engine
}

func assetRequest(engine http.Handler, path, country string, trusted bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if trusted {
		req.RemoteAddr = "192.0.2.1:4321"
	} else {
		req.RemoteAddr = "203.0.113.2:4321"
	}
	if country != "" {
		req.Header.Set("CF-IPCountry", country)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func TestRegionalFrontendAssets(t *testing.T) {
	server, fixture, engine := deliveryHarness(t)
	manifest := server.manifest()
	require.NotNil(t, manifest, "use a current frontend production build with frontend-assets.json")
	require.Len(t, manifest.id, 64)
	for _, tc := range []struct{ country, origin, region string }{{"cn", fixture.assets.ChinaOrigin, "cn"}, {"US", fixture.assets.GlobalOrigin, "global"}, {"HK", fixture.assets.GlobalOrigin, "global"}} {
		require.Eventually(t, func() bool {
			return assetRequest(engine, "/home", tc.country, true).Header().Get("X-Sub2API-Assets") == tc.region
		}, time.Second, 5*time.Millisecond)
		res := assetRequest(engine, "/admin/settings", tc.country, true)
		body := res.Body.String()
		require.Equal(t, 200, res.Code)
		require.Contains(t, body, "Test &amp; &lt;demo&gt;")
		require.Contains(t, body, `href="/assets/logo-original.svg"`)
		require.Contains(t, body, `/assets/keep.js \u003c/script\u003e`)
		require.NotContains(t, body, NonceHTMLPlaceholder)
		require.Contains(t, body, `window.__APP_CONFIG__=`)
		require.Contains(t, body, `crossorigin="anonymous"`)
		require.NotContains(t, body, `src="/assets/s2a-app-`)
		require.NotContains(t, body, `href="/assets/vendor-`)
		prefix := tc.origin + "/s2a/" + manifest.id + "/"
		require.Contains(t, body, `src="`+prefix+"assets/s2a-app-")
		require.Contains(t, body, `rel="modulepreload"`)
		require.Contains(t, body, `href="`+prefix+"assets/")
		require.GreaterOrEqual(t, strings.Count(body, ` integrity="sha384-`), 2)
		for _, pair := range regexp.MustCompile(`(?:src|href)="`+regexp.QuoteMeta(prefix)+`([^"]+)"[^>]*integrity="([^"]+)"`).FindAllStringSubmatch(body, -1) {
			require.Equal(t, manifest.integrity[pair[1]], pair[2])
		}
		require.Less(t, strings.Index(body, "window.__S2A_ASSETS__"), strings.Index(body, "type=\"module\""))
		policy := res.Header().Get("Content-Security-Policy")
		require.Contains(t, policy, prefix)
		require.NotContains(t, policy, "*.example.org")
		nonce := regexp.MustCompile(`'nonce-([^']+)'`).FindStringSubmatch(policy)
		require.Len(t, nonce, 2)
		require.Equal(t, 2, strings.Count(body, `nonce="`+nonce[1]+`"`))
		require.Contains(t, res.Header().Get("Cache-Control"), "no-store")
		require.NotContains(t, assetRequest(engine, "/", tc.country, true).Body.String(), nonce[1])
		require.Empty(t, res.Header().Get("Access-Control-Allow-Origin"))
		require.NotEqual(t, res.Header().Get("ETag"), assetRequest(engine, "/", "", true).Header().Get("ETag"))
	}

	for _, tc := range []struct {
		path, country string
		trusted       bool
	}{
		{"/home", "CN", false}, {"/home", "", true}, {"/home", "XX", true}, {"/home", "T1", true}, {"/home", "CN,US", true},
		{"/home?__asset_try=local", "US", true}, {"/setup", "CN", true}, {"/AUTH/callback", "CN", true}, {"/payment/result", "US", true}, {"/oauth/authorize", "CN", true}, {"/reset-password", "US", true},
	} {
		res := assetRequest(engine, tc.path, tc.country, tc.trusted)
		require.NotContains(t, res.Body.String(), "/s2a/", tc.path)
		require.NotContains(t, res.Header().Get("Content-Security-Policy"), "/s2a/")
	}
	require.Contains(t, assetRequest(engine, "/home?__asset_try=local", "CN", true).Body.String(), "recoverStartup")
	require.NotEqual(t, assetRequest(engine, "/", "US", true).Header().Get("ETag"), assetRequest(engine, "/", "CN", true).Header().Get("ETag"))
	fixture.assets.UnknownRegion = "cn"
	fixture.assets.GlobalOrigin = "local"
	server.InvalidateCache()
	require.Contains(t, assetRequest(engine, "/", "", false).Body.String(), fixture.assets.ChinaOrigin)
	require.NotContains(t, assetRequest(engine, "/", "US", true).Body.String(), "/s2a/")
	require.NoError(t, os.Mkdir(filepath.Join(server.overrideDir, "assets"), 0755))
	server.InvalidateCache()
	require.NotContains(t, assetRequest(engine, "/", "CN", true).Body.String(), "/s2a/")
}

func TestLoginAssetsWithRestrictedConnectSrc(t *testing.T) {
	server, fixture, engine := deliveryHarnessWithPolicy(t, "default-src 'self'; connect-src 'self' https://api.example.org; object-src 'none'")
	manifest := server.manifest()
	require.NotNil(t, manifest)
	for _, tc := range []struct{ country, region, origin, other string }{
		{"CN", "cn", fixture.assets.ChinaOrigin, fixture.assets.GlobalOrigin},
		{"US", "global", fixture.assets.GlobalOrigin, fixture.assets.ChinaOrigin},
	} {
		require.Eventually(t, func() bool {
			return assetRequest(engine, "/login", tc.country, true).Header().Get("X-Sub2API-Assets") == tc.region
		}, time.Second, 5*time.Millisecond)
		res := assetRequest(engine, "/login", tc.country, true)
		policies := res.Header().Values("Content-Security-Policy")
		require.Len(t, policies, 1)
		policy := policies[0]
		require.NotContains(t, policy, tc.other)
		require.Contains(t, policy, "object-src 'none'")
		prefix := tc.origin + "/s2a/" + manifest.id + "/"
		for _, name := range []string{"script-src", "style-src", "connect-src"} {
			directive := regexp.MustCompile(`(?:^|;)\s*` + name + `\s+([^;]+)`).FindStringSubmatch(policy)
			require.Len(t, directive, 2, name)
			sources := strings.Fields(directive[1])
			require.Contains(t, sources, "'self'")
			if name == "connect-src" {
				require.Contains(t, sources, "https://api.example.org")
				require.Contains(t, sources, prefix+"assets/")
				require.NotContains(t, sources, "https:")
				require.NotContains(t, sources, "*")
				require.NotContains(t, sources, tc.origin)
				require.NotContains(t, sources, prefix)
			} else {
				require.Contains(t, sources, prefix)
			}
		}
		local := assetRequest(engine, "/login?__asset_try=local", tc.country, true)
		require.NotContains(t, local.Header().Get("Content-Security-Policy"), "/s2a/")
		require.Contains(t, local.Header().Get("Content-Security-Policy"), "https://api.example.org")
	}
}

func TestBlockedOrDisabledFrontendAssets(t *testing.T) {
	server, fixture, engine := deliveryHarness(t)
	fixture.assets.Enabled = false
	var calls atomic.Int32
	wait := make(chan struct{})
	server.delivery.probe = func(ctx context.Context, _, _ string) bool {
		calls.Add(1)
		select {
		case <-wait:
		case <-ctx.Done():
		}
		return false
	}
	for range 3 {
		res := assetRequest(engine, "/home", "CN", true)
		require.NotContains(t, res.Body.String(), "__S2A_ASSETS__")
		require.NotContains(t, res.Body.String(), "example.org")
		require.Empty(t, res.Header().Get("X-Sub2API-Assets"))
	}
	require.Nil(t, server.delivery.sources)
	fixture.assets.Enabled = true
	server.InvalidateCache()
	var wg sync.WaitGroup
	for range 30 {
		wg.Go(func() {
			res := assetRequest(engine, "/home", "CN", true)
			if res.Header().Get("X-Sub2API-Assets") != "local" {
				t.Error("not ready must stay local")
			}
		})
	}
	wg.Wait()
	close(wait)
	require.Eventually(t, func() bool { return calls.Load() == 1 }, time.Second, time.Millisecond)
	require.NotContains(t, assetRequest(engine, "/", "CN", true).Body.String(), "/s2a/")
	require.Equal(t, int32(1), calls.Load())
}

func TestSettingsOutageSharesLocalFallbackUntilInvalidation(t *testing.T) {
	provider := &mockSettingsProvider{err: context.DeadlineExceeded}
	s, err := NewFrontendServer(provider)
	require.NoError(t, err)
	engine := gin.New()
	engine.Use(s.Middleware())
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			res := assetRequest(engine, "/home", "CN", false)
			if res.Code != http.StatusOK || res.Body.String() != string(s.baseHTML) {
				t.Error("missing local template while settings unavailable")
			}
		})
	}
	wg.Wait()
	require.Equal(t, 1, provider.called)
	provider.err = nil
	provider.settings = map[string]string{"site_name": "Recovered"}
	s.InvalidateCache()
	require.Contains(t, assetRequest(engine, "/home", "", false).Body.String(), "Recovered")
	require.Equal(t, 2, provider.called)
}

type markerTransport func(req *http.Request) (*http.Response, error)

func (f markerTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
func TestAssetMarkerContract(t *testing.T) {
	id := strings.Repeat("b", 64)
	prefix := "https://static.example.org/s2a/" + id + "/"
	for _, tc := range []struct {
		code       int
		cors, body string
		ok         bool
	}{
		{200, "*", id + "\n", true}, {401, "*", id, false}, {200, "", id, false}, {302, "*", id, false}, {200, "*", "<html>not found</html>", false}, {200, "*", id + strings.Repeat(" ", 128), false},
	} {
		transport := markerTransport(func(req *http.Request) (*http.Response, error) {
			require.Equal(t, prefix+"ready.txt", req.URL.String())
			require.Empty(t, req.Header.Get("Authorization"))
			require.Empty(t, req.Header.Get("Cookie"))
			return &http.Response{StatusCode: tc.code, Header: http.Header{"Access-Control-Allow-Origin": []string{tc.cors}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})
		require.Equal(t, tc.ok, checkAssetMarker(context.Background(), transport, prefix, id))
	}
	data, err := json.Marshal(map[string]string{"assets/app-abcdefgh.js": "sha384-bad"})
	require.NoError(t, err)
	require.Nil(t, readAssetManifest(fstest.MapFS{assetInventory: &fstest.MapFile{Data: data}, "assets/app-abcdefgh.js": &fstest.MapFile{Data: []byte("different content")}}))
}

func TestAssetMissIsNotSPAFallback(t *testing.T) {
	_, _, server := deliveryHarness(t)
	legacy := gin.New()
	legacy.Use(ServeEmbeddedFrontend())
	for _, app := range []*gin.Engine{server, legacy} {
		for _, path := range []string{"/assets/missing-test.js", "/assets/removed-12345678.css", "/frontend-assets.json"} {
			res := assetRequest(app, path, "", false)
			require.Equal(t, 404, res.Code)
			require.Equal(t, "no-store", res.Header().Get("Cache-Control"))
			require.NotContains(t, res.Body.String(), "<!doctype html>")
		}
		require.Equal(t, 200, assetRequest(app, "/admin/settings", "", false).Code)
	}
}
