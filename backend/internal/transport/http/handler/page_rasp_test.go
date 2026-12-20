package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type raspPageSettings struct{ ports.SettingRepository }

func (raspPageSettings) GetValue(context.Context, string) (string, error) {
	return `[{"page_slug":"guide","visibility":"user"},{"page_slug":"linked","visibility":"user"},{"page_slug":"restricted","visibility":"admin"}]`, nil
}

func TestRASPPageDelivery(t *testing.T) {
	before := rasp.Current()
	t.Cleanup(func() { rasp.Install(before) })
	rasp.Install(rasp.New(rasp.Block, false))
	root := t.TempDir()
	h := NewPageHandler(root, appsettings.NewSettingService(raspPageSettings{}, nil))
	imageDir := filepath.Join(h.pagesDir, "guide")
	require.NoError(t, os.MkdirAll(imageDir, 0700))
	require.NoError(t, os.Symlink("guide", filepath.Join(h.pagesDir, "linked")))
	require.NoError(t, os.WriteFile(filepath.Join(imageDir, "test.png"), []byte("0123456789"), 0600))
	page := filepath.Join(h.pagesDir, "guide.md")
	require.NoError(t, os.WriteFile(page, []byte("# Hello"), 0600))
	r := gin.New()
	r.GET("/pages/:slug", h.GetPageContent)
	r.GET("/pages/:slug/images/*filename", h.ServePageImage)
	get := func(path, byteRange string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if byteRange != "" {
			req.Header.Set("Range", byteRange)
		}
		r.ServeHTTP(rec, req)
		return rec
	}
	require.Equal(t, "# Hello", get("/pages/guide", "").Body.String())
	require.Equal(t, http.StatusNotFound, get("/pages/restricted", "").Code)
	require.Equal(t, http.StatusNotFound, get("/pages/restricted/images/test.png", "").Code)
	require.Equal(t, http.StatusNotFound, get("/pages/linked/images/test.png", "").Code)
	rec := get("/pages/guide/images/test.png", "bytes=2-4")
	require.Equal(t, http.StatusPartialContent, rec.Code)
	require.Equal(t, "234", rec.Body.String())
	require.Equal(t, "bytes 2-4/10", rec.Header().Get("Content-Range"))
	require.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	modified := rec.Header().Get("Last-Modified")
	require.NotEmpty(t, modified)
	req := httptest.NewRequest("GET", "/pages/guide/images/test.png", nil)
	req.Header.Set("If-Modified-Since", modified)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotModified, rec.Code)
	require.NoError(t, os.WriteFile(page, []byte(strings.Repeat("a", maxPageFileSize+1)), 0600))
	require.Equal(t, http.StatusRequestEntityTooLarge, get("/pages/guide", "").Code)

	fixture := filepath.Join(root, "fixture")
	require.NoError(t, os.WriteFile(fixture, []byte("benign fixture"), 0600))
	require.NoError(t, os.Remove(page))
	require.NoError(t, os.Symlink(fixture, page))
	require.NoError(t, os.Symlink(fixture, filepath.Join(imageDir, "external.png")))
	for _, mode := range []rasp.Mode{rasp.Audit, rasp.Off, rasp.Block} {
		rasp.Install(rasp.New(mode, false))
		got := get("/pages/guide", "")
		if mode == rasp.Block {
			require.Equal(t, http.StatusNotFound, got.Code)
			require.NotContains(t, got.Body.String(), "fixture")
		} else {
			require.Equal(t, http.StatusOK, got.Code)
		}
		require.Equal(t, http.StatusNotFound, get("/pages/guide/images/external.png", "").Code)
	}
}
