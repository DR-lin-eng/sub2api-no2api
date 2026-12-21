package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

var errVideoUpstreamRedirect = errors.New("unexpected redirect status")

const (
	openAIVideoAPIKeyFilesPurpose     = "user_data"
	openAIVideoAPIKeyUploadTimeout    = openaivideo.DefaultUploadTimeout
	openAIVideoAPIKeyDeleteTimeout    = 5 * time.Second
	maxOpenAIAPIKeyFilesResponseBytes = 1 << 20
	maxOpenAIAPIKeyFileIDLen          = 256
)

// Treat a completed upload as a point of no return. All later operations
// stay on this exact credential, destination and egress route.
type videoRelay struct {
	account                *domain.Account
	filesURL, responsesURL string
	token, proxyURL        string
}

func (s *OpenAIGatewayService) newVideoRelay(ctx context.Context, account *domain.Account) (*videoRelay, error) {
	if s.cfg == nil || account == nil || !account.IsOpenAIApiKey() {
		return nil, openaivideo.ErrUnsupported
	}
	base, err := s.ValidateUpstreamBaseURL(account.GetOpenAIBaseURL())
	if err != nil {
		return nil, err
	}
	token, _, err := s.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, openaivideo.ErrUnsupported
	}
	relay := &videoRelay{account: account, filesURL: buildOpenAIFilesURL(base), responsesURL: BuildOpenAIResponsesURL(base), token: token}
	if account.ProxyID != nil && account.Proxy != nil {
		relay.proxyURL = account.Proxy.URL()
	}
	return relay, nil
}

func isValidUpstreamVideoFileID(id string) bool {
	if len(id) == 0 || len(id) > maxOpenAIAPIKeyFileIDLen || id == "." || strings.Contains(id, "..") {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if c <= 0x20 || c >= 0x7f {
			return false
		}
		switch c {
		case '/', '\\', '?', '#', '%':
			return false
		}
	}
	return true
}

func sanitizeVideoRelayFilename(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.LastIndexAny(name, `/\\`); i >= 0 {
		name = name[i+1:]
	}
	buf := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x20 || c == 0x7f || c == '"' || c == '\\' {
			continue
		}
		buf = append(buf, c)
	}
	cleaned := strings.TrimSpace(string(buf))
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "video.mp4"
	}
	return cleaned
}

// buildZeroCopyVideoMultipartBody keeps the staged MP4 as the only large
// allocation. The multipart framing is small and the body can be reopened
// by the transport without copying the MP4.
func buildZeroCopyVideoMultipartBody(filename string, videoData []byte) (contentType string, contentLength int64, openBody func() io.ReadCloser) {
	boundary := multipart.NewWriter(io.Discard).Boundary()
	safeFilename := sanitizeVideoRelayFilename(filename)
	prefix := []byte("--" + boundary +
		"\r\nContent-Disposition: form-data; name=\"purpose\"\r\n\r\n" +
		openAIVideoAPIKeyFilesPurpose +
		"\r\n--" + boundary +
		"\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" +
		safeFilename + "\"\r\nContent-Type: video/mp4\r\n\r\n")
	suffix := []byte("\r\n--" + boundary + "--\r\n")
	contentType = "multipart/form-data; boundary=" + boundary
	contentLength = int64(len(prefix)) + int64(len(videoData)) + int64(len(suffix))
	openBody = func() io.ReadCloser {
		return io.NopCloser(io.MultiReader(bytes.NewReader(prefix), bytes.NewReader(videoData), bytes.NewReader(suffix)))
	}
	return contentType, contentLength, openBody
}

func (s *OpenAIGatewayService) applyOpenAIAPIKeyVideoFileHeaders(ctx context.Context, req *http.Request, account *domain.Account, token, contentType string) error {
	authHeaders, err := s.buildOpenAIAuthenticationHeaders(ctx, account, token)
	if err != nil {
		return fmt.Errorf("build OpenAI authentication headers: %w", err)
	}
	for key, values := range authHeaders {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	req.Header.Set("Accept", "application/json")
	if customUA := account.GetOpenAIUserAgent(); customUA != "" {
		req.Header.Set("User-Agent", customUA)
	}
	if s.cfg != nil && s.cfg.Gateway.ForceCodexCLI {
		req.Header.Set("User-Agent", appsettings.CodexCLIUserAgent)
	}
	account.ApplyHeaderOverridesWithContext(ctx, req.Header)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return nil
}

// Close the body on cancellation even for transports whose Read does not
// observe the request context. Only one goroutine may close it.
func closeVideoRelayBody(ctx context.Context, body io.ReadCloser) func() {
	closeBody := sync.OnceFunc(func() { _ = body.Close() })
	stop := context.AfterFunc(ctx, closeBody)
	return func() { stop(); closeBody() }
}

func (s *OpenAIGatewayService) uploadVideoRelayFile(ctx context.Context, c *gin.Context, relay *videoRelay, model string) (string, error) {
	uploadCtx, cancel := context.WithTimeout(ctx, openAIVideoAPIKeyUploadTimeout)
	defer cancel()
	ct, length, openBody := buildZeroCopyVideoMultipartBody(openaivideo.FileName(ctx), openaivideo.File(ctx))
	req, err := http.NewRequestWithContext(uploadCtx, http.MethodPost, relay.filesURL, openBody())
	if err != nil {
		return "", err
	}
	req.ContentLength = length
	req.GetBody = func() (io.ReadCloser, error) { return openBody(), nil }
	if err := s.applyOpenAIAPIKeyVideoFileHeaders(uploadCtx, req, relay.account, relay.token, ct); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	resp, err := s.doOpenAIVideoDirectHTTP(req, relay.proxyURL, relay.account, false)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if uploadCtx.Err() != nil {
			return "", s.writeOpenAIVideoLocalError(c, http.StatusGatewayTimeout, "upstream_error", "Video upload to upstream timed out", openaivideo.ErrIdleTimeout)
		}
		if errors.Is(err, errVideoUpstreamRedirect) {
			return "", s.writeOpenAIVideoPostUploadFailure(c, err)
		}
		return "", s.handleOpenAIUpstreamTransportError(ctx, c, relay.account, err, false)
	}
	defer closeVideoRelayBody(uploadCtx, resp.Body)()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxOpenAIAPIKeyFilesResponseBytes+1))
	if err != nil || len(raw) > maxOpenAIAPIKeyFilesResponseBytes {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if uploadCtx.Err() != nil {
			return "", s.writeOpenAIVideoLocalError(c, http.StatusGatewayTimeout, "upstream_error", "Video upload to upstream timed out", openaivideo.ErrIdleTimeout)
		}
		return "", s.writeOpenAIVideoPostUploadFailure(c, openaivideo.NewPostUploadStatusError(http.StatusBadGateway))
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return "", s.videoRelayHTTPError(ctx, c, relay, resp, raw, model, true, nil)
	}
	id := gjson.GetBytes(raw, "id")
	if resp.StatusCode < http.StatusOK || !gjson.ValidBytes(raw) || id.Type != gjson.String || !isValidUpstreamVideoFileID(id.Str) {
		return "", s.writeOpenAIVideoPostUploadFailure(c, openaivideo.NewPostUploadStatusError(http.StatusBadGateway))
	}
	return strings.Clone(id.Str), nil
}

func (s *OpenAIGatewayService) deleteVideoRelayFile(ctx context.Context, relay *videoRelay, id string) {
	target, err := appendOpenAIFilesIDURL(relay.filesURL, id)
	if err != nil {
		return
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), openAIVideoAPIKeyDeleteTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cleanup, http.MethodDelete, target, nil)
	if err != nil || s.applyOpenAIAPIKeyVideoFileHeaders(cleanup, req, relay.account, relay.token, "") != nil {
		return
	}
	resp, err := s.doOpenAIVideoDirectHTTP(req, relay.proxyURL, relay.account, false)
	if err != nil {
		return
	}
	defer closeVideoRelayBody(cleanup, resp.Body)()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
}

func (s *OpenAIGatewayService) videoRelayHTTPError(ctx context.Context, c *gin.Context, r *videoRelay, resp *http.Response, body []byte, model string, upload bool, usage *domain.OpenAIUsage) error {
	status := resp.StatusCode
	body = s.redactAgentIdentitySensitiveBody(ctx, r.account, body)
	if _, policy := openAIUpstreamPolicyErrorDetails(body); policy {
		markOpenAICyberPolicyEvent(c, body, status, usage)
		if ctx.Err() == nil && !c.Writer.Written() {
			_, _ = writeOpenAIUpstreamPolicyError(c, status, body)
		}
		return openaivideo.NewModerationError(openAIPolicyClientStatus(status), "Request blocked by content policy")
	}
	msg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(body)))
	ops.SetOpsUpstreamError(c, status, msg, "")
	if upload {
		switch status {
		case http.StatusBadRequest, http.StatusUnsupportedMediaType:
			return s.writeOpenAIVideoLocalError(c, http.StatusBadRequest, "invalid_request_error", "Video upstream rejected the uploaded file", openaivideo.NewTurnError("video upstream rejected uploaded file"))
		case http.StatusRequestEntityTooLarge:
			return s.writeOpenAIVideoLocalError(c, status, "invalid_request_error", "Video file exceeds the upstream size limit", openaivideo.NewTurnError("video file exceeds upstream size limit"))
		case http.StatusUnprocessableEntity:
			return s.writeOpenAIVideoLocalError(c, status, "invalid_request_error", openaivideo.ErrUnsupported.Error(), openaivideo.ErrUnsupported)
		}
	}
	if !upload && status == http.StatusUnprocessableEntity {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if msg == "" {
			msg = openaivideo.ErrUnsupported.Error()
		}
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalModelConfiguration)
		return s.writeOpenAIVideoLocalError(c, status, "invalid_request_error", msg, openaivideo.NewTurnError(msg))
	}
	kind := "error"
	if upload {
		kind = "failover"
	}
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform: r.account.Platform, AccountID: r.account.ID, AccountName: r.account.Name,
		UpstreamStatusCode: status, UpstreamRequestID: resp.Header.Get("x-request-id"), Kind: kind, Message: msg,
	})
	if upload {
		// A missing Files endpoint or a full staging store says nothing about
		// model health. Retain the original sticky binding on this request.
		code := strings.TrimSpace(gjson.GetBytes(body, "error.code").Str)
		if code == "" {
			code = strings.TrimSpace(gjson.GetBytes(body, "code").Str)
		}
		if status == http.StatusNotFound || status == http.StatusMethodNotAllowed || status == http.StatusNotImplemented ||
			(status == http.StatusTooManyRequests && code == "video_storage_quota_exceeded") ||
			(status == http.StatusServiceUnavailable && code == "video_storage_full") {
			return &domain.UpstreamFailoverError{StatusCode: status, ResponseBody: body, ResponseHeaders: resp.Header.Clone(), Scope: domain.GatewayFailureScopeRequest, NextAccountAction: domain.NextAccountRetry}
		}
	}
	_ = s.handleFailoverSideEffects(ctx, resp, r.account, body, model)
	if upload {
		return gatewayprotocol.NewOpenAIUpstreamFailoverError(status, resp.Header, body, msg, false)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return s.writeOpenAIVideoPostUploadFailure(c, openaivideo.NewPostUploadStatusError(status))
}
