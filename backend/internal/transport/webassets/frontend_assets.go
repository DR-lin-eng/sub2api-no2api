//go:build embed

package web

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

//go:embed asset_recovery.js
var recoveryScript []byte

const assetInventory = "frontend-assets.json"

type assetManifest struct {
	id        string
	integrity map[string]string
}

func readAssetManifest(dist fs.FS) *assetManifest {
	data, err := fs.ReadFile(dist, assetInventory)
	var files map[string]string
	if err != nil || json.Unmarshal(data, &files) != nil || len(files) == 0 {
		return nil
	}
	for name, sri := range files {
		if !fs.ValidPath(name) || !isFingerprintedEmbeddedAssetPath(name) {
			return nil
		}
		b, err := fs.ReadFile(dist, name)
		if err != nil {
			return nil
		}
		digest := sha512.Sum384(b)
		if sri != "sha384-"+base64.StdEncoding.EncodeToString(digest[:]) {
			return nil
		}
	}
	id := sha256.Sum256(data)
	return &assetManifest{id: hex.EncodeToString(id[:]), integrity: files}
}

type frontendVariants struct {
	unknown       string
	china, global *assetPage
}

type assetPage struct {
	prefix string
	html   *CachedHTML
}

type assetSettingsProvider interface {
	FrontendAssetSettings() domain.FrontendAssets
}

// Build at most two external templates, never rewrite any injected user content.
func (s *FrontendServer) buildVariants(settings any, settingsJSON []byte) *frontendVariants {
	provider, ok := settings.(assetSettingsProvider)
	if !ok {
		return nil
	}
	policy := provider.FrontendAssetSettings()
	if !policy.Enabled {
		return nil
	}
	if s.overrideDir != "" {
		if _, err := os.Stat(filepath.Join(s.overrideDir, "assets")); !os.IsNotExist(err) {
			return nil
		}
	}
	manifest := s.manifest()
	if manifest == nil {
		return nil
	}
	build := func(origin string) *assetPage {
		if origin == domain.FrontendAssetLocal {
			return nil
		}
		normalized, err := config.NormalizeFrontendAssetOrigin(origin)
		if err != nil || origin != normalized {
			return nil
		}
		prefix := origin + "/s2a/" + manifest.id + "/"
		template := manifest.externalTemplate(s.baseHTML, prefix)
		if template == nil {
			return nil
		}
		rendered := injectSettingsInto(template, settingsJSON)
		return &assetPage{prefix: prefix, html: newCachedHTML(rendered)}
	}
	pages := &frontendVariants{unknown: policy.UnknownRegion, china: build(policy.ChinaOrigin)}
	if policy.ChinaOrigin == policy.GlobalOrigin {
		pages.global = pages.china
	} else {
		pages.global = build(policy.GlobalOrigin)
	}
	if pages.china == nil && pages.global == nil {
		return nil
	}
	return pages
}

func (m *assetManifest) externalTemplate(template []byte, prefix string) []byte {
	var out bytes.Buffer
	tok := html.NewTokenizer(bytes.NewReader(template))
	var entry string
	for {
		kind := tok.Next()
		if kind == html.ErrorToken {
			if tok.Err() != io.EOF || entry == "" {
				return nil
			}
			break
		}
		raw := tok.Raw()
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			tag := tok.Token()
			if tag.Data == "script" || tag.Data == "link" {
				key, rel := -1, ""
				for i, a := range tag.Attr {
					if a.Key == "rel" {
						rel = a.Val
					}
					if (a.Key == "src" && tag.Data == "script") || (a.Key == "href" && tag.Data == "link") {
						key = i
					}
				}
				if key >= 0 && (tag.Data == "script" || rel == "stylesheet" || rel == "modulepreload") {
					path, valid := strings.CutPrefix(tag.Attr[key].Val, "/")
					sri, ok := m.integrity[path]
					if !valid || !ok {
						return nil
					}
					tag.Attr[key].Val = prefix + path
					if tag.Data == "script" {
						if entry != "" {
							return nil
						}
						entry = prefix + path
					}
					attrs := tag.Attr[:0]
					for _, a := range tag.Attr {
						if a.Key != "crossorigin" && a.Key != "integrity" {
							attrs = append(attrs, a)
						}
					}
					tag.Attr = append(attrs, html.Attribute{Key: "crossorigin", Val: "anonymous"}, html.Attribute{Key: "integrity", Val: sri})
					out.WriteString(tag.String())
					continue
				}
			}
		}
		out.Write(raw)
	}
	return withRecovery(out.Bytes(), prefix, entry)
}

func withRecovery(template []byte, prefix, entry string) []byte {
	head := bytes.Index(template, []byte("<head>"))
	if head < 0 {
		return nil
	}
	head += len("<head>")
	var buffer bytes.Buffer
	buffer.Grow(len(template) + len(recoveryScript) + len(prefix) + len(entry) + 128)
	buffer.Write(template[:head])
	buffer.WriteString(`<script nonce="` + NonceHTMLPlaceholder + `" data-asset-prefix="` + html.EscapeString(prefix) + `" data-asset-entry="` + html.EscapeString(entry) + `">`)
	buffer.Write(recoveryScript)
	buffer.WriteString("</script>")
	buffer.Write(template[head:])
	return buffer.Bytes()
}

// Never automatically replay a callback, a payment return or a setup flow.
func localOnlyPage(path string) bool {
	path = strings.ToLower(strings.TrimSuffix(path, "/"))
	for _, root := range []string{"/setup", "/auth", "/oauth", "/payment", "/reset-password", "/email-verify"} {
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}

func assetRegion(c *gin.Context, unknown string) string {
	if !ip.ForwardedHeadersTrusted(c) {
		return unknown
	}
	for _, h := range []string{"CF-IPCountry", "X-Country-Code"} {
		values := c.Request.Header.Values(h)
		if len(values) == 0 {
			continue
		}
		if len(values) != 1 {
			return unknown
		}
		country := strings.ToUpper(strings.TrimSpace(values[0]))
		if country == "CN" {
			return domain.FrontendRegionChina
		}
		if len(country) == 2 && country != "XX" && country != "ZZ" && country[0] >= 'A' && country[0] <= 'Z' && country[1] >= 'A' && country[1] <= 'Z' {
			return domain.FrontendRegionGlobal
		}
		return unknown
	}
	return unknown
}

func (s *FrontendServer) pageForRequest(c *gin.Context, local *CachedHTML) *CachedHTML {
	pages := local.variants
	if pages == nil || localOnlyPage(c.Request.URL.Path) {
		return local
	}
	c.Header("X-Sub2API-Assets", domain.FrontendAssetLocal)
	c.Header("X-Sub2API-Asset-Build", s.manifest().id)
	if c.Query("__asset_try") == domain.FrontendAssetLocal {
		if local.retry != nil {
			return local.retry
		}
		return local
	}
	region := assetRegion(c, pages.unknown)
	var page *assetPage
	switch region {
	case domain.FrontendRegionChina:
		page = pages.china
	case domain.FrontendRegionGlobal:
		page = pages.global
	}
	if page == nil || !s.delivery.ready(page.prefix, s.manifest().id) {
		return local
	}
	middleware.AllowFrontendAssets(c, page.prefix)
	c.Header("X-Sub2API-Assets", region)
	return page.html
}

// Resource misses must not return a 200 SPA document or a cacheable error.
func rejectAssetMiss(c *gin.Context, cleanPath string) bool {
	if cleanPath != "assets" && !strings.HasPrefix(cleanPath, "assets/") && cleanPath != assetInventory {
		return false
	}
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatus(http.StatusNotFound)
	return true
}
