package openaivideo

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

// SetUploadTimeout overrides the per-upload total wall-clock read deadline.
func (s *Store) SetUploadTimeout(d time.Duration) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.uploadTimeout = d
	s.mu.Unlock()
}

// Upload handles POST /v1/files (multipart/form-data: file + purpose=user_data).
func (s *Store) Upload(c *gin.Context, owner OwnerHash, hasOwner bool) {
	if s == nil {
		RejectUnread(c)
		writeFileError(c, http.StatusServiceUnavailable, "server_error", "video_storage_full", "", "Temporary video storage is unavailable")
		return
	}
	if !hasOwner {
		RejectUnread(c)
		writeFileError(c, http.StatusUnauthorized, "authentication_error", "invalid_api_key", "", "Authenticated caller identity is required")
		return
	}
	mediaType, params, errMedia := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if errMedia != nil || mediaType != "multipart/form-data" || params["boundary"] == "" || c.Request == nil || c.Request.Body == nil {
		RejectUnread(c)
		writeFileError(c, http.StatusBadRequest, "invalid_request_error", "invalid_multipart", "", "Request must be multipart/form-data with file and purpose fields")
		return
	}
	reserved := s.maxFile
	if cl := c.Request.ContentLength; cl > 0 && cl < reserved {
		reserved = cl
	}
	switch s.reserve(owner, reserved) {
	case reserveOK:
	case reserveOwnerLimit:
		RejectUnread(c)
		writeFileError(c, http.StatusTooManyRequests, "rate_limit_error", "video_storage_quota_exceeded", "", "Too much temporary video storage in use by this caller; delete files or retry later")
		return
	default:
		RejectUnread(c)
		writeFileError(c, http.StatusServiceUnavailable, "server_error", "video_storage_full", "", "Temporary video storage is full; retry later")
		return
	}
	committed := false
	defer func() {
		if !committed {
			s.release(owner, reserved)
		}
	}()

	s.mu.Lock()
	uploadTimeout := s.uploadTimeout
	s.mu.Unlock()
	uploadBody, stopDeadline := newUploadDeadlineReader(c.Writer, c.Request.Body, uploadTimeout)
	body := http.MaxBytesReader(c.Writer, uploadBody, s.maxFile+multipartOverhead)
	mr := multipart.NewReader(body, params["boundary"])
	data, filename, purpose, status, message := readUpload(mr, reserved, s.maxFile)
	stopDeadline()
	if status != 0 {
		// The body may be only partially consumed; never reuse the connection.
		c.Header("Connection", "close")
		code := "invalid_multipart"
		errType := "invalid_request_error"
		switch status {
		case http.StatusRequestEntityTooLarge:
			code = "file_too_large"
		case http.StatusRequestTimeout:
			code = "upload_timeout"
		}
		writeFileError(c, status, errType, code, "", message)
		return
	}
	if purpose != filePurpose {
		writeFileError(c, http.StatusBadRequest, "invalid_request_error", "invalid_purpose", "purpose", "purpose must be user_data")
		return
	}
	if len(data) == 0 {
		writeFileError(c, http.StatusBadRequest, "invalid_request_error", "missing_file", "file", "file is required")
		return
	}
	if errMP4 := ValidateMP4(data); errMP4 != nil {
		writeFileError(c, http.StatusBadRequest, "invalid_request_error", "invalid_file_format", "file", "file must be an MP4 video: "+errMP4.Error())
		return
	}
	// Trim the read buffer to its exact size when the transient copy fits the
	// budget; otherwise keep it and account its full capacity.
	// Retain small multipart overhead in the charged capacity. Avoid a second
	// full MP4 allocation for large, known-length uploads.
	if cap(data) > len(data) && (len(data) < 64<<10 || cap(data)-len(data) > 64<<10) && s.reserveExtra(owner, int64(len(data))) {
		exact := make([]byte, len(data))
		copy(exact, data)
		data = exact
		s.releaseExtra(owner, int64(len(data)))
	}

	id, entry, ok := s.commit(owner, data, sanitizeFilename(filename), reserved)
	if !ok {
		writeFileError(c, http.StatusServiceUnavailable, "server_error", "video_storage_full", "", "Temporary video storage is full; retry later")
		return
	}
	committed = true

	doc := newStringDoc(`{}`)
	for _, kv := range []struct {
		k string
		v any
	}{
		{"id", id},
		{"object", "file"},
		{"bytes", int64(len(entry.data))},
		{"created_at", entry.created.Unix()},
		{"expires_at", entry.expires.Unix()},
		{"filename", entry.filename},
		{"purpose", filePurpose},
		{"status", "processed"},
	} {
		if errSet := doc.Set(kv.k, kv.v); errSet != nil {
			writeFileError(c, http.StatusInternalServerError, "server_error", "", "", "Failed to build response")
			return
		}
	}
	if errSet := doc.SetRaw("status_details", "null"); errSet != nil {
		writeFileError(c, http.StatusInternalServerError, "server_error", "", "", "Failed to build response")
		return
	}
	c.Data(http.StatusOK, "application/json", doc.Bytes())
}

// readUpload streams multipart parts into memory without spooling to disk.
// A non-zero status reports a request failure.
func readUpload(mr *multipart.Reader, reserved, maxFile int64) (data []byte, filename, purpose string, status int, message string) {
	var sawFile, sawPurpose bool
	for fields := 0; ; fields++ {
		part, errPart := mr.NextPart()
		if errors.Is(errPart, io.EOF) {
			break
		}
		if errPart != nil {
			return nil, "", "", bodyErrorStatus(errPart), bodyErrorMessage(errPart, maxFile)
		}
		if fields >= maxMultipartFields {
			return nil, "", "", http.StatusBadRequest, "too many multipart fields"
		}
		switch part.FormName() {
		case "file":
			if sawFile {
				return nil, "", "", http.StatusBadRequest, "exactly one file is required"
			}
			sawFile = true
			filename = part.FileName()
			buf, errRead := readPartLimited(part, reserved)
			if errors.Is(errRead, errTooLarge) && reserved < maxFile {
				errRead = errContentLenMismatch
			}
			if errRead != nil {
				return nil, "", "", bodyErrorStatus(errRead), bodyErrorMessage(errRead, maxFile)
			}
			data = buf
		case "purpose":
			if sawPurpose {
				return nil, "", "", http.StatusBadRequest, "purpose must be provided once"
			}
			sawPurpose = true
			raw, errRead := readPartLimited(part, maxPurposeBytes)
			if errors.Is(errRead, errTooLarge) {
				return nil, "", "", http.StatusBadRequest, "purpose must be user_data"
			}
			if errRead != nil {
				return nil, "", "", bodyErrorStatus(errRead), bodyErrorMessage(errRead, maxFile)
			}
			purpose = string(raw)
		default:
			return nil, "", "", http.StatusBadRequest, "unsupported multipart field"
		}
		if errClose := part.Close(); errClose != nil {
			return nil, "", "", bodyErrorStatus(errClose), bodyErrorMessage(errClose, maxFile)
		}
	}
	if !sawFile {
		return nil, "", "", http.StatusBadRequest, "file is required"
	}
	if !sawPurpose {
		return nil, "", "", http.StatusBadRequest, "purpose must be user_data"
	}
	return data, filename, purpose, 0, ""
}

// readPartLimited reads at most limit bytes into a single pre-sized buffer so
// memory never exceeds the reservation made for it.
func readPartLimited(r io.Reader, limit int64) ([]byte, error) {
	buf := make([]byte, 0, limit)
	for {
		if int64(len(buf)) == limit {
			var probe [1]byte
			n, err := io.ReadFull(r, probe[:])
			if n > 0 {
				return nil, errTooLarge
			}
			if errors.Is(err, io.EOF) {
				return buf, nil
			}
			return nil, err
		}
		n, err := r.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if errors.Is(err, io.EOF) {
			return buf, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

type uploadDeadlineReader struct {
	body     io.ReadCloser
	deadline time.Time
	timedOut *atomic.Bool
}

func newUploadDeadlineReader(w http.ResponseWriter, body io.ReadCloser, timeout time.Duration) (io.ReadCloser, func()) {
	if timeout <= 0 || body == nil {
		return body, func() {}
	}
	deadline := time.Now().Add(timeout)
	timedOut := &atomic.Bool{}
	done := make(chan struct{})
	exited := make(chan struct{})
	var stopOnce sync.Once
	rc := http.NewResponseController(w)
	go func() {
		defer close(exited)
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		select {
		case <-done:
			return
		case <-timer.C:
			timedOut.Store(true)
			_ = rc.SetReadDeadline(time.Unix(1, 0))
		}
		// Re-apply past deadline briefly while Read unwinds so an outer per-read
		// idle wrapper cannot push the socket deadline forward on a race.
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				_ = rc.SetReadDeadline(time.Unix(1, 0))
			}
		}
	}()
	stop := func() {
		stopOnce.Do(func() {
			close(done)
		})
		<-exited
	}
	return &uploadDeadlineReader{
		body:     body,
		deadline: deadline,
		timedOut: timedOut,
	}, stop
}

func (r *uploadDeadlineReader) Read(p []byte) (int, error) {
	if r.timedOut.Load() || !time.Now().Before(r.deadline) {
		r.timedOut.Store(true)
		return 0, errUploadTimeout
	}
	n, err := r.body.Read(p)
	if r.timedOut.Load() || !time.Now().Before(r.deadline) {
		r.timedOut.Store(true)
		return 0, errUploadTimeout
	}
	return n, err
}

func (r *uploadDeadlineReader) Close() error {
	return r.body.Close()
}

func bodyErrorStatus(err error) int {
	if errors.Is(err, errUploadTimeout) {
		return http.StatusRequestTimeout
	}
	var maxErr *http.MaxBytesError
	if errors.Is(err, errTooLarge) || errors.As(err, &maxErr) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}

func bodyErrorMessage(err error, maxFile int64) string {
	switch bodyErrorStatus(err) {
	case http.StatusRequestTimeout:
		return "upload timed out before request body completed"
	case http.StatusRequestEntityTooLarge:
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) && maxErr.Limit > 0 && maxErr.Limit < maxFile {
			return "request body exceeds maximum allowed size"
		}
		return "file exceeds the maximum size of " + formatMiB(maxFile)
	default:
		return "malformed multipart request"
	}
}

func formatMiB(n int64) string {
	if n%(1<<20) == 0 {
		return strconv.FormatInt(n>>20, 10) + " MiB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

// RejectUnread asks the server to close a connection whose request body was not read.
func RejectUnread(c *gin.Context) {
	if c != nil && c.Request != nil && (c.Request.ContentLength != 0 || len(c.Request.TransferEncoding) > 0) {
		c.Header("Connection", "close")
	}
}
