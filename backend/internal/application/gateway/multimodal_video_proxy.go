package gateway

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
	"github.com/gin-gonic/gin"
)

// Keep the browser preview and server download budgets aligned. No signed
// URL is stored, logged, or accepted from the client.
const generatedVideoMaxBytes int64 = 256 << 20

var errVideoArtifact = errors.New("video artifact unavailable")

func (s *OpenAIGatewayService) publicVideoURL(raw string) (string, error) {
	allowHTTP := s.cfg != nil && s.cfg.Security.URLAllowlist.AllowInsecureHTTP
	validated, err := urlvalidator.ValidatePublicHTTPURL(raw, allowHTTP)
	if err != nil || len(raw) > 16384 || strings.ContainsAny(raw, "#\\") {
		return "", errVideoArtifact
	}
	return validated, nil
}

// proxyGeneratedVideo is entered only after owner and settlement checks.
// Build a fresh public-destination request on every hop: the API key, header
// overrides, cookies and the previous signed URL (Referer) must stay private.
func (s *OpenAIGatewayService) proxyGeneratedVideo(ctx context.Context, c *gin.Context, account *domain.Account, raw string) error {
	if s.httpUpstream == nil || c == nil || c.Writer == nil {
		return errVideoArtifact
	}
	byteRange := strings.TrimSpace(c.GetHeader("Range"))
	if byteRange != "" && !validVideoRange(byteRange) {
		c.Status(http.StatusRequestedRangeNotSatisfiable)
		c.Writer.WriteHeaderNow()
		ops.MarkResponseCommitted(c)
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, accounttransport.PublicVideoDownloadTimeout)
	defer cancel()
	ctx = accounttransport.WithPublicVideoDownload(ctx)
	for redirects := 0; redirects <= 5; redirects++ {
		target, err := s.publicVideoURL(raw)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return errVideoArtifact
		}
		req.Header.Set("Accept", "video/*, application/octet-stream")
		req.Header.Set("Accept-Encoding", "identity")
		if byteRange != "" {
			req.Header.Set("Range", byteRange)
		}
		resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req, "", account)
		if err != nil {
			// url.Error can contain the complete signed URL.
			return errVideoArtifact
		}
		switch resp.StatusCode {
		case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			_ = resp.Body.Close()
			location := resp.Header.Get("Location")
			next, err := req.URL.Parse(location)
			if err != nil || location == "" || (req.URL.Scheme == "https" && next.Scheme != "https") {
				return errVideoArtifact
			}
			raw = next.String()
		default:
			defer func() { _ = resp.Body.Close() }()
			return writeGeneratedVideo(c, resp, byteRange)
		}
	}
	return errVideoArtifact
}

func validVideoRange(value string) bool {
	span, ok := strings.CutPrefix(value, "bytes=")
	if !ok || len(span) > 41 {
		return false
	}
	left, right, ok := strings.Cut(span, "-")
	if !ok {
		return false
	}
	start, errStart := strconv.ParseUint(left, 10, 63)
	end, errEnd := strconv.ParseUint(right, 10, 63)
	if left == "" {
		return errEnd == nil && end > 0
	}
	return errStart == nil && (right == "" || (errEnd == nil && end >= start))
}

func videoRangeLength(value string, status int) (int64, bool) {
	span, total, ok := strings.Cut(value, "/")
	size, err := strconv.ParseInt(total, 10, 64)
	if !ok || err != nil || size < 0 || size > generatedVideoMaxBytes {
		return 0, false
	}
	if status == http.StatusRequestedRangeNotSatisfiable {
		return 0, span == "bytes *"
	}
	raw, ok := strings.CutPrefix(span, "bytes ")
	if !ok {
		return 0, false
	}
	left, right, _ := strings.Cut(raw, "-")
	start, errStart := strconv.ParseUint(left, 10, 63)
	end, errEnd := strconv.ParseUint(right, 10, 63)
	if errStart != nil || errEnd != nil || end < start || end >= uint64(size) {
		return 0, false
	}
	return int64(end - start + 1), true
}

func writeGeneratedVideo(c *gin.Context, resp *http.Response, requestedRange string) error {
	length := resp.ContentLength
	contentRange := ""
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
		contentRange = resp.Header.Get("Content-Range")
		span, ok := videoRangeLength(contentRange, resp.StatusCode)
		if requestedRange == "" || !ok {
			return errVideoArtifact
		}
		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			c.Header("Content-Range", contentRange)
			c.Status(resp.StatusCode)
			c.Writer.WriteHeaderNow()
			ops.MarkResponseCommitted(c)
			return nil
		}
		if length >= 0 && length != span {
			return errVideoArtifact
		}
		length = span
	default:
		return errVideoArtifact
	}
	if length > generatedVideoMaxBytes || length == 0 {
		return errVideoArtifact
	}
	typ, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	typ = strings.ToLower(strings.TrimSpace(typ))
	switch typ {
	case "video/mp4", "video/webm", "video/quicktime", "video/ogg", "video/mpeg", "video/x-m4v", "video/x-matroska", "application/octet-stream":
	default:
		return errVideoArtifact
	}
	reader := bufio.NewReader(resp.Body)
	prefix, err := reader.Peek(512)
	if len(prefix) == 0 || (err != nil && err != io.EOF) {
		return errVideoArtifact
	}
	if detected := http.DetectContentType(prefix); strings.HasPrefix(detected, "text/html") || strings.HasPrefix(detected, "text/xml") {
		return errVideoArtifact
	}
	c.Header("Content-Type", typ)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	if contentRange != "" {
		c.Header("Content-Range", contentRange)
	}
	if contentRange != "" || resp.Header.Get("Accept-Ranges") == "bytes" {
		c.Header("Accept-Ranges", "bytes")
	}
	if length > 0 {
		c.Header("Content-Length", strconv.FormatInt(length, 10))
	}
	c.Status(resp.StatusCode)
	ops.MarkResponseCommitted(c)
	if length > 0 {
		_, err = io.CopyN(c.Writer, reader, length)
	} else {
		_, err = io.Copy(c.Writer, io.LimitReader(reader, generatedVideoMaxBytes))
	}
	if err != nil {
		return errVideoArtifact
	}
	return nil
}
