package openaivideo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	backendBaseURL = "https://chatgpt.com/backend-api"
	filesURL       = backendBaseURL + "/files"
	mcpURL         = backendBaseURL + "/ps/mcp"

	fileURIPrefix   = "sediment://"
	fileUseCase     = "codex"
	uploadLimit     = 512 * 1024 * 1024
	maxBlobAttempts = 5

	videoConnectorID     = "connector_openai_video_tool"
	videoViewTool        = "video_understanding.video_view"
	videoViewAction      = "video_view"
	videoViewResourceURI = "/connector_openai_video_tool/implicit_link::connector_openai_video_tool/video_view"

	mcpProtocolVersion = "2025-06-18"
	mcpClientName      = "codex-mcp-client"
	mcpClientVersion   = "0.177.4"
	productSKU         = "codex"
	originator         = "codex_cli_rs"

	viewResolution = 360
	maxFrames      = 12
	maxSourceRef   = 1024

	maxJSONResponseBytes     = 1 << 20
	maxMCPResponseBytes      = 64 << 20
	mcpEnvelopeOverheadBytes = 512 << 10
	workingReadChunkBytes    = 64 << 10
	maxErrorBodyBytes        = 512

	// DefaultMaxTurnFrameBytes is the total data-URL byte budget allowed for
	// extracted video frames across all rounds of one video_read request.
	DefaultMaxTurnFrameBytes = 16 << 20
	// DefaultIdleReadTimeout bounds stalls between upstream stream chunks when
	// no explicit timeout is configured by the caller.
	DefaultIdleReadTimeout = 180 * time.Second
)

var (
	createTimeout      = 30 * time.Second
	blobAttemptTimeout = 60 * time.Second
	blobUploadTimeout  = 2 * time.Minute
	finalizeRetryDelay = 250 * time.Millisecond
	finalizeTimeout    = 60 * time.Second
	blobBackoffBase    = 125 * time.Millisecond
	maxBlobRetryDelay  = 10 * time.Second
	mcpHeaderTimeout   = 30 * time.Second
	mcpCloseTimeout    = 5 * time.Second
	nowFunc            = time.Now
	sleepContext       = defaultSleep
	uploadHostSuffixes = []string{".blob.core.windows.net", ".oaiusercontent.com"}

	blockedUploadHeader = map[string]bool{
		"authorization":       true,
		"proxy-authorization": true,
		"cookie":              true,
		"chatgpt-account-id":  true,
		"x-openai-fedramp":    true,
		"host":                true,
		"content-length":      true,
		"transfer-encoding":   true,
		"connection":          true,
	}
)

// HTTPDoFunc executes a single outbound HTTP request without following redirects.
type HTTPDoFunc func(req *http.Request) (*http.Response, error)

// Remote uploads video files and inspects sampled frames via the hosted video
// understanding service associated with an OpenAI OAuth account.
type Remote struct {
	Do                     HTTPDoFunc
	Token                  string
	AccountID              string
	UserAgent              string
	FedRAMP                bool
	HeaderTimeout          time.Duration
	IdleReadTimeout        time.Duration
	DisableIdleReadTimeout bool
}

func (r Remote) effectiveHeaderTimeout() time.Duration {
	if r.HeaderTimeout > 0 {
		return r.HeaderTimeout
	}
	if r.DisableIdleReadTimeout {
		return 0
	}
	return mcpHeaderTimeout
}

func (r Remote) effectiveIdleReadTimeout() time.Duration {
	if r.DisableIdleReadTimeout {
		return 0
	}
	if r.IdleReadTimeout > 0 {
		return r.IdleReadTimeout
	}
	return DefaultIdleReadTimeout
}

func withStageTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}

type frameByteBudgetKey struct{}

// WithFrameByteBudget attaches the remaining per-request frame byte budget to
// ctx so Remote.View enforces it while reading and decoding MCP payloads.
func WithFrameByteBudget(ctx context.Context, remainingBytes int) context.Context {
	return context.WithValue(ctx, frameByteBudgetKey{}, remainingBytes)
}

func frameByteBudgetFromContext(ctx context.Context) int {
	if ctx != nil {
		if v, ok := ctx.Value(frameByteBudgetKey{}).(int); ok {
			if v <= 0 {
				return 0
			}
			if v < DefaultMaxTurnFrameBytes {
				return v
			}
		}
	}
	return DefaultMaxTurnFrameBytes
}

// Upload stores data as an upstream file and returns its sediment:// reference.
// A non-empty model attributes the upload to the video_view action.
func (r Remote) Upload(ctx context.Context, data []byte, model string) (string, error) {
	if err := r.checkReady(); err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", errors.New("openaivideo: empty upload")
	}
	if len(data) > uploadLimit {
		return "", fmt.Errorf("openaivideo: video is too large: %d bytes exceeds the limit of %d bytes", len(data), uploadLimit)
	}

	createDoc := newStringDoc(`{}`)
	if err := setAll(createDoc,
		"file_name", videoFileName(data),
		"file_size", len(data),
		"use_case", fileUseCase,
	); err != nil {
		return "", err
	}
	if model = strings.TrimSpace(model); model != "" {
		if err := setAll(createDoc,
			"codex_connector_id", videoConnectorID,
			"codex_action_name", videoViewAction,
			"codex_model", model,
		); err != nil {
			return "", err
		}
	}
	createBody := createDoc.Bytes()
	createCtx, cancelCreate := withStageTimeout(ctx, createTimeout)
	created, err := r.postBackendJSON(createCtx, ctx, filesURL, createBody)
	cancelCreate()
	if err != nil {
		return "", err
	}
	var createResp struct {
		FileID             string            `json:"file_id"`
		UploadURL          string            `json:"upload_url"`
		UploadHeaders      map[string]string `json:"upload_headers"`
		PDFC2PAReservation bool              `json:"pdf_c2pa_reservation"`
	}
	if err = json.Unmarshal(created, &createResp); err != nil {
		return "", fmt.Errorf("openaivideo: decode file create response: %w", err)
	}
	if !validFileID(createResp.FileID) {
		return "", errors.New("openaivideo: file create response has an invalid file_id")
	}
	uploadURL, err := validateUploadURL(createResp.UploadURL)
	if err != nil {
		return "", err
	}
	if err = putBlob(ctx, r.Do, uploadURL, createResp.UploadHeaders, data); err != nil {
		return "", err
	}

	finalizeDoc := newStringDoc(`{}`)
	if createResp.PDFC2PAReservation {
		if err = finalizeDoc.SetRawBytes("pdf_c2pa_create_request", createBody); err != nil {
			return "", fmt.Errorf("openaivideo: build finalize request: %w", err)
		}
	}
	if err = r.finalize(ctx, createResp.FileID, finalizeDoc.Bytes()); err != nil {
		return "", err
	}
	return fileURIPrefix + createResp.FileID, nil
}

// View returns up to 12 frames of ref between start and end as image data URLs, in order.
// end <= 0 lets the server choose the window end; fps <= 0 uses the server default.
func (r Remote) View(ctx context.Context, ref string, start, end, fps float64) ([]string, error) {
	if err := r.checkReady(); err != nil {
		return nil, err
	}
	if len(ref) > maxSourceRef || !strings.HasPrefix(ref, fileURIPrefix) || !validFileID(strings.TrimPrefix(ref, fileURIPrefix)) {
		return nil, errors.New("openaivideo: source ref must be sediment://file_<id>")
	}
	if start < 0 || math.IsNaN(start) || math.IsInf(start, 0) || math.IsNaN(end) || math.IsInf(end, 0) {
		return nil, errors.New("openaivideo: start and end must be finite and start must be >= 0")
	}
	if end > 0 && end <= start {
		return nil, errors.New("openaivideo: end must be greater than start")
	}
	if fps > 60 || math.IsNaN(fps) {
		return nil, errors.New("openaivideo: fps must be in (0, 60]")
	}

	args := newStringDoc(`{}`)
	if err := setAll(args, "source_ref", ref, "start", start); err != nil {
		return nil, err
	}
	if end > 0 {
		if err := args.Set("end", end); err != nil {
			return nil, err
		}
	}
	if fps > 0 {
		if err := args.Set("fps", fps); err != nil {
			return nil, err
		}
	}
	if err := setAll(args, "resolution", viewResolution); err != nil {
		return nil, err
	}
	if err := args.SetRaw("modalities", `["frames"]`); err != nil {
		return nil, err
	}

	call := newStringDoc(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{}}`)
	if err := setAll(call,
		"params.name", videoViewTool,
		"params._meta._codex_apps.resource_uri", videoViewResourceURI,
		"params._meta._codex_apps.contains_mcp_source", true,
		"params._meta._codex_apps.call_id", "call_"+uuid.NewString(),
	); err != nil {
		return nil, err
	}
	if err := call.SetRawBytes("params.arguments", args.Bytes()); err != nil {
		return nil, err
	}

	frameBudget := frameByteBudgetFromContext(ctx)
	if frameBudget <= 0 {
		return nil, NewFrameBudgetExceededError()
	}

	session := &mcpSession{
		remote:         r,
		toolReadLimit:  int64(frameBudget) + mcpEnvelopeOverheadBytes,
		workingLease:   WorkingLeaseFromContext(ctx),
		headerTimeout:  r.effectiveHeaderTimeout(),
		idleReadTimout: r.effectiveIdleReadTimeout(),
	}
	if session.workingLease != nil {
		defer session.workingLease.ClearReadBytes()
	}
	defer session.close(ctx)
	if err := session.initialize(ctx); err != nil {
		return nil, err
	}
	result, err := session.request(ctx, call.Bytes(), "1")
	if err != nil {
		return nil, err
	}
	frames, _, err := framesFromResult(result, frameBudget, session.workingLease)
	if err != nil {
		return nil, err
	}
	return frames, nil
}

func (r Remote) checkReady() error {
	if strings.TrimSpace(r.Token) == "" {
		return errors.New("openaivideo: missing access token")
	}
	if r.Do == nil {
		return errors.New("openaivideo: missing HTTP transport")
	}
	return nil
}

func (r Remote) setAuthHeaders(req *http.Request) {
	req.Host = "chatgpt.com"
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(r.Token))
	if accountID := strings.TrimSpace(r.AccountID); accountID != "" {
		req.Header.Set("ChatGPT-Account-ID", accountID)
	}
	if ua := strings.TrimSpace(r.UserAgent); ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	if r.FedRAMP {
		req.Header.Set("X-OpenAI-FedRAMP", "true")
	}
}

func (r Remote) postBackendJSON(opCtx, parentCtx context.Context, target string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(opCtx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("openaivideo: build request: %w", err)
	}
	r.setAuthHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.Do(req)
	if err != nil {
		if parentCtx != nil && parentCtx.Err() != nil {
			return nil, parentCtx.Err()
		}
		if opCtx.Err() != nil {
			return nil, fmt.Errorf("openaivideo: request %s timed out", target)
		}
		return nil, fmt.Errorf("openaivideo: request %s: %w", target, err)
	}
	stopCloseOnDeadline := context.AfterFunc(opCtx, func() {
		_ = resp.Body.Close()
	})
	defer stopCloseOnDeadline()
	defer closeBody(resp)
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusTooManyRequests {
		rawBody, _ := readLimited(resp.Body, maxErrorBodyBytes)
		if target == filesURL {
			return nil, NewPreUploadStatusError(resp.StatusCode, resp.Header, rawBody)
		}
		return nil, NewPostUploadStatusError(resp.StatusCode)
	}
	payload, err := readLimited(resp.Body, maxJSONResponseBytes)
	if err != nil {
		if parentCtx != nil && parentCtx.Err() != nil {
			return nil, parentCtx.Err()
		}
		if opCtx.Err() != nil {
			return nil, fmt.Errorf("openaivideo: read %s response timed out", target)
		}
		return nil, fmt.Errorf("openaivideo: read %s response: %w", target, err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode > 299 {
		return nil, fmt.Errorf("openaivideo: request %s failed with status %d: %s", target, resp.StatusCode, errorBody(payload))
	}
	return payload, nil
}

func (r Remote) finalize(ctx context.Context, fileID string, body []byte) error {
	target := filesURL + "/" + fileID + "/uploaded"
	finalizeCtx, cancel := withStageTimeout(ctx, finalizeTimeout)
	defer cancel()
	for {
		payload, err := r.postBackendJSON(finalizeCtx, ctx, target, body)
		if err != nil {
			if ctx.Err() == nil && (finalizeCtx.Err() != nil || errors.Is(err, context.DeadlineExceeded)) {
				return fmt.Errorf("openaivideo: upload finalization timed out for %s", fileID)
			}
			return err
		}
		var status struct {
			Status       string `json:"status"`
			DownloadURL  string `json:"download_url"`
			ErrorMessage string `json:"error_message"`
		}
		if err = json.Unmarshal(payload, &status); err != nil {
			return fmt.Errorf("openaivideo: decode finalize response: %w", err)
		}
		switch status.Status {
		case "success":
			if status.DownloadURL == "" {
				return fmt.Errorf("openaivideo: upload for %s failed: missing download_url", fileID)
			}
			return nil
		case "retry":
			if err = sleepContext(finalizeCtx, finalizeRetryDelay); err != nil {
				if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
					return fmt.Errorf("openaivideo: upload finalization timed out for %s", fileID)
				}
				return err
			}
		default:
			message := status.ErrorMessage
			if message == "" {
				message = "upload finalization returned an error"
			}
			return fmt.Errorf("openaivideo: upload for %s failed: %s", fileID, message)
		}
	}
}

// putBlob sends the video bytes to the signed upload URL without credentials.
// Errors report only the hostname because the query string holds the signature.
func putBlob(ctx context.Context, do HTTPDoFunc, target *url.URL, uploadHeaders map[string]string, data []byte) error {
	host := target.Hostname()
	started := nowFunc()
	uploadCtx, cancelUpload := withStageTimeout(ctx, blobUploadTimeout)
	defer cancelUpload()
	for attempt := 1; ; attempt++ {
		requestID := uuid.NewString()
		attemptCtx, cancelAttempt := withStageTimeout(uploadCtx, blobAttemptTimeout)
		req, err := http.NewRequestWithContext(attemptCtx, http.MethodPut, target.String(), bytes.NewReader(data))
		if err != nil {
			cancelAttempt()
			return fmt.Errorf("openaivideo: build blob upload request for %s", host)
		}
		req.ContentLength = int64(len(data))
		req.Header.Set("x-ms-blob-type", "BlockBlob")
		req.Header.Set("x-ms-client-request-id", requestID)
		for name, value := range uploadHeaders {
			if blockedUploadHeader[strings.ToLower(strings.TrimSpace(name))] {
				continue
			}
			req.Header.Set(name, value)
		}

		var (
			failure     error
			retryable   bool
			serverDelay time.Duration
			hasDelay    bool
		)
		resp, errDo := do(req)
		if errDo != nil {
			attemptTimedOut := attemptCtx.Err() != nil && ctx.Err() == nil
			cancelAttempt()
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if uploadCtx.Err() != nil {
				return fmt.Errorf("openaivideo: blob upload to %s timed out after %d ms (azure_client_request_id=%s)",
					host, nowFunc().Sub(started).Milliseconds(), requestID)
			}
			var urlErr *url.Error
			if errors.As(errDo, &urlErr) {
				errDo = urlErr.Err
			}
			if attemptTimedOut {
				failure = fmt.Errorf("openaivideo: blob upload attempt to %s timed out after %d ms (azure_client_request_id=%s)",
					host, nowFunc().Sub(started).Milliseconds(), requestID)
			} else {
				failure = fmt.Errorf("openaivideo: blob upload to %s failed after %d ms (azure_client_request_id=%s): %v",
					host, nowFunc().Sub(started).Milliseconds(), requestID, errDo)
			}
			retryable = true
		} else {
			stopCloseOnDeadline := context.AfterFunc(attemptCtx, func() {
				_ = resp.Body.Close()
			})
			_, errDrain := io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBodyBytes))
			stopCloseOnDeadline()
			closeBody(resp)
			attemptTimedOut := errDrain != nil && attemptCtx.Err() != nil && ctx.Err() == nil
			cancelAttempt()
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if attemptTimedOut {
				if uploadCtx.Err() != nil {
					return fmt.Errorf("openaivideo: blob upload to %s timed out after %d ms (azure_client_request_id=%s)",
						host, nowFunc().Sub(started).Milliseconds(), requestID)
				}
				failure = fmt.Errorf("openaivideo: blob upload response read from %s timed out after %d ms (azure_client_request_id=%s)",
					host, nowFunc().Sub(started).Milliseconds(), requestID)
				retryable = true
			} else if resp.StatusCode >= http.StatusOK && resp.StatusCode <= 299 {
				return nil
			} else {
				failure = fmt.Errorf("openaivideo: blob upload to %s failed with status %d (azure_client_request_id=%s, azure_request_id=%s, azure_error_code=%s)",
					host, resp.StatusCode, requestID, headerOr(resp.Header, "x-ms-request-id"), headerOr(resp.Header, "x-ms-error-code"))
				retryable = isRetryableBlobStatus(resp.StatusCode)
				serverDelay, hasDelay = blobRetryAfter(resp.Header)
			}
		}
		if !retryable || attempt >= maxBlobAttempts || uploadCtx.Err() != nil {
			return failure
		}
		delay := serverDelay
		if !hasDelay {
			delay = backoff(blobBackoffBase, attempt)
		}
		if err = sleepContext(uploadCtx, delay); err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("openaivideo: blob upload to %s timed out after %d ms (azure_client_request_id=%s)",
				host, nowFunc().Sub(started).Milliseconds(), requestID)
		}
	}
}

func validateUploadURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Opaque != "" {
		return nil, errors.New("openaivideo: upload_url is not an allowed HTTPS upload URL")
	}
	if port := parsed.Port(); port != "" && port != "443" {
		return nil, errors.New("openaivideo: upload_url is not an allowed HTTPS upload URL")
	}
	host := strings.ToLower(parsed.Hostname())
	for _, suffix := range uploadHostSuffixes {
		if len(host) > len(suffix) && strings.HasSuffix(host, suffix) && validHostLabels(strings.TrimSuffix(host, suffix)) {
			return parsed, nil
		}
	}
	return nil, errors.New("openaivideo: upload_url host is not a known upload host")
}

func validHostLabels(prefix string) bool {
	for _, label := range strings.Split(prefix, ".") {
		if label == "" {
			return false
		}
		for i := 0; i < len(label); i++ {
			if !isDNSLabelChar(label[i]) {
				return false
			}
		}
	}
	return true
}

func isDNSLabelChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
}
