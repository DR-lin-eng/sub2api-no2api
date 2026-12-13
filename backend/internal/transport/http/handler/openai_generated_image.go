package handler

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/gin-gonic/gin"
)

// GeneratedImage proxies a short-lived image URL previously emitted by the
// Images API. The filename is a SHA-256 key; the upstream URL remains in Redis.
func (h *OpenAIGatewayHandler) GeneratedImage(c *gin.Context) {
	if h == nil || h.gatewayService == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	resp, err := h.gatewayService.OpenGeneratedImage(c.Request.Context(), c.Param("filename"), c.Request.Header)
	if err != nil {
		switch {
		case errors.Is(err, gatewaycore.ErrGeneratedImageNotFound):
			c.Status(http.StatusNotFound)
		case errors.Is(err, gatewaycore.ErrGeneratedImageUnavailable):
			c.Status(http.StatusServiceUnavailable)
		default:
			c.Status(http.StatusBadGateway)
		}
		return
	}
	defer func() { _ = resp.Body.Close() }()

	for _, header := range []string{
		"Accept-Ranges",
		"Content-Disposition",
		"Content-Range",
		"ETag",
		"Expires",
		"Last-Modified",
	} {
		if value := resp.Header.Get(header); value != "" {
			c.Header(header, value)
		}
	}
	c.Header("Cache-Control", "public, max-age=1800")
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Content-Type", contentType)
	if resp.ContentLength >= 0 {
		c.Header("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}
	c.Status(resp.StatusCode)
	// Mapped URLs are public short-lived capabilities. Keep chunked or
	// misleading upstream responses from turning this endpoint into an
	// unbounded bandwidth and worker proxy.
	_, _ = io.Copy(c.Writer, io.LimitReader(resp.Body, gatewaycore.GeneratedImageProxyMaxBytes))
}
