package openaivideo

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

const sseReaderBufBytes = 32 * 1024

func readAllWithWorkingLease(r io.Reader, maxBytes int64, lease *WorkingLease) ([]byte, error) {
	initialCap := int(min(int64(workingReadChunkBytes), max(maxBytes, 512)))
	if lease != nil {
		if err := lease.AddReadBytes(int64(initialCap)); err != nil {
			return nil, err
		}
	}
	buf := make([]byte, 0, initialCap)
	for {
		if len(buf) == cap(buf) {
			oldCap := cap(buf)
			nextCap := oldCap * 2
			if maxBytes > 0 && int64(nextCap) > maxBytes+1 {
				nextCap = int(maxBytes + 1)
			}
			if nextCap <= oldCap {
				nextCap = oldCap + 512
			}
			if lease != nil {
				if err := lease.AddReadBytes(int64(nextCap)); err != nil {
					return nil, err
				}
			}
			grown := make([]byte, len(buf), nextCap)
			copy(grown, buf)
			buf = grown
			if lease != nil && oldCap > 0 {
				lease.ReleaseReadBytes(int64(oldCap))
			}
		}
		n, err := r.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if err != nil {
			if errors.Is(err, io.EOF) {
				return buf, nil
			}
			return nil, err
		}
	}
}

func appendWithWorkingLease(dst, src []byte, maxBytes int, lease *WorkingLease) ([]byte, error) {
	if len(src) == 0 {
		return dst, nil
	}
	need := len(dst) + len(src)
	if maxBytes > 0 && need > maxBytes {
		return nil, bufio.ErrTooLong
	}
	if need > cap(dst) {
		oldCap := cap(dst)
		nextCap := max(oldCap*2, sseReaderBufBytes)
		if nextCap < need {
			nextCap = need
		}
		if maxBytes > 0 && nextCap > maxBytes {
			nextCap = maxBytes
		}
		if lease != nil {
			if err := lease.AddReadBytes(int64(nextCap)); err != nil {
				return nil, err
			}
		}
		grown := make([]byte, len(dst), nextCap)
		copy(grown, dst)
		dst = grown
		if lease != nil && oldCap > 0 {
			lease.ReleaseReadBytes(int64(oldCap))
		}
	}
	return append(dst, src...), nil
}

func readEventStream(body io.Reader, id string, maxTokenBytes int, lease *WorkingLease) ([]byte, error) {
	if maxTokenBytes <= 64*1024 {
		maxTokenBytes = maxJSONResponseBytes
	}
	if lease != nil {
		if err := lease.AddReadBytes(sseReaderBufBytes); err != nil {
			return nil, err
		}
	}
	br := bufio.NewReaderSize(body, sseReaderBufBytes)
	var (
		data      []byte
		hasData   bool
		eventName string
	)
	mapStreamErr := func(err error) error {
		if errors.Is(err, ErrIdleTimeout) {
			return err
		}
		if _, ok := errors.AsType[TurnError](err); ok {
			return err
		}
		if _, ok := errors.AsType[MemoryLimitError](err); ok {
			return err
		}
		if errors.Is(err, bufio.ErrTooLong) && id == "1" {
			return NewFrameBudgetExceededError()
		}
		return fmt.Errorf("openaivideo: read MCP event stream: %w", err)
	}
	discardRestOfLine := func() error {
		for {
			_, err := br.ReadSlice('\n')
			if errors.Is(err, bufio.ErrBufferFull) {
				continue
			}
			return err
		}
	}

	for {
		frag, err := br.ReadSlice('\n')
		partial := errors.Is(err, bufio.ErrBufferFull)
		if len(frag) > 0 || errors.Is(err, io.EOF) {
			if !partial {
				frag = bytes.TrimRight(frag, "\r\n")
			}
			if len(frag) == 0 && !partial {
				if err == nil || hasData {
					if hasData && (eventName == "" || eventName == "message") && isResponseFor(data, id) {
						return data, nil
					}
					data = data[:0]
					hasData = false
					eventName = ""
				}
			} else if len(frag) > 0 && frag[0] == ':' {
				if partial {
					err = discardRestOfLine()
				}
			} else {
				field, value, hasColon := bytes.Cut(frag, []byte(":"))
				if !hasColon && partial {
					// Field name alone exceeded 32 KiB; discard unknown oversized field.
					err = discardRestOfLine()
				} else {
					if hasColon && len(value) > 0 && value[0] == ' ' {
						value = value[1:]
					} else if !hasColon {
						value = nil
					}
					switch string(field) {
					case "data":
						var errAppend error
						if hasData {
							data, errAppend = appendWithWorkingLease(data, []byte("\n"), maxTokenBytes, lease)
						}
						if errAppend == nil {
							data, errAppend = appendWithWorkingLease(data, value, maxTokenBytes, lease)
						}
						for partial && errAppend == nil {
							more, moreErr := br.ReadSlice('\n')
							partial = errors.Is(moreErr, bufio.ErrBufferFull)
							if !partial {
								more = bytes.TrimRight(more, "\r\n")
							}
							data, errAppend = appendWithWorkingLease(data, more, maxTokenBytes, lease)
							err = moreErr
						}
						if errAppend != nil {
							return nil, mapStreamErr(errAppend)
						}
						// Strip a trailing '\r' in the rare case '\r' and '\n' straddled a 32 KiB boundary.
						if len(data) > 0 && data[len(data)-1] == '\r' {
							data = data[:len(data)-1]
						}
						hasData = true
					case "event":
						ev := append([]byte(nil), value...)
						for partial {
							more, moreErr := br.ReadSlice('\n')
							partial = errors.Is(moreErr, bufio.ErrBufferFull)
							if !partial {
								more = bytes.TrimRight(more, "\r\n")
							}
							if len(ev)+len(more) <= 256 {
								ev = append(ev, more...)
							}
							err = moreErr
						}
						eventName = string(bytes.TrimRight(ev, "\r"))
					default:
						if partial {
							err = discardRestOfLine()
						}
					}
				}
			}
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, mapStreamErr(err)
		}
	}
	if hasData && (eventName == "" || eventName == "message") && isResponseFor(data, id) {
		return data, nil
	}
	return nil, errors.New("openaivideo: MCP event stream ended without a response")
}

func isResponseFor(message []byte, id string) bool {
	parsed := jsonview.ParseRaw(message)
	if parsed.Get("method").Exists() {
		return false
	}
	return strings.TrimSpace(parsed.Get("id").Raw) == id && (parsed.Get("result").Exists() || parsed.Get("error").Exists())
}

func framesFromResult(result []byte, maxFrameBytes int, lease *WorkingLease) ([]string, int, error) {
	if maxFrameBytes <= 0 {
		maxFrameBytes = DefaultMaxTurnFrameBytes
	}
	if len(result) == 0 || !gjson.ValidBytes(result) {
		return nil, 0, errors.New("openaivideo: decode video_view result: invalid JSON")
	}
	parsed := jsonview.ParseRaw(result)
	if !parsed.IsObject() {
		return nil, 0, errors.New("openaivideo: decode video_view result: expected JSON object")
	}
	if isErrVal := parsed.Get("isError"); isErrVal.Exists() && isErrVal.Type != gjson.Null && !isErrVal.IsBool() {
		return nil, 0, errors.New("openaivideo: decode video_view result: invalid isError")
	}
	isError := parsed.Get("isError").Bool()
	content := parsed.Get("content")
	if !content.IsArray() {
		return nil, 0, errors.New("openaivideo: decode video_view result: missing content array")
	}
	var text string
	frames := make([]string, 0, maxFrames)
	totalBytes := 0
	var reservedBytes int64
	refundOnErr := func() {
		if lease != nil && reservedBytes > 0 {
			lease.ReleaseFrameBytes(reservedBytes)
			reservedBytes = 0
		}
	}
	for _, block := range content.Array() {
		if !block.IsObject() {
			refundOnErr()
			return nil, 0, errors.New("openaivideo: decode video_view result: invalid content block")
		}
		switch block.Get("type").String() {
		case "text":
			if text == "" {
				text = block.Get("text").String()
			}
		case "image":
			if isError || len(frames) == maxFrames {
				continue
			}
			mimeType := block.Get("mimeType").String()
			if !validImageMIME(mimeType) {
				refundOnErr()
				return nil, 0, fmt.Errorf("openaivideo: video_view returned unsupported image type %q", truncate(mimeType))
			}
			dataStr := block.Get("data").String()
			frameLen := len("data:") + len(mimeType) + len(";base64,") + len(dataStr)
			if totalBytes+frameLen > maxFrameBytes {
				refundOnErr()
				return nil, 0, NewFrameBudgetExceededError()
			}
			if !validStdBase64(dataStr) {
				refundOnErr()
				return nil, 0, errors.New("openaivideo: video_view returned invalid base64 image data")
			}
			if lease != nil {
				if errReserve := lease.AddFrameBytes(int64(frameLen)); errReserve != nil {
					refundOnErr()
					return nil, 0, errReserve
				}
				reservedBytes += int64(frameLen)
			}
			frames = append(frames, "data:"+mimeType+";base64,"+dataStr)
			totalBytes += frameLen
		}
	}
	if isError {
		refundOnErr()
		return nil, 0, fmt.Errorf("openaivideo: video_view failed: %s", truncate(text))
	}
	if len(frames) == 0 {
		refundOnErr()
		return nil, 0, fmt.Errorf("%w: %s", ErrNoVideoFrames, truncate(text))
	}
	return frames, totalBytes, nil
}

func videoFileName(data []byte) string {
	if bytes.HasPrefix(data, []byte{0x1a, 0x45, 0xdf, 0xa3}) {
		return "video.webm"
	}
	return "video.mp4"
}

func validImageMIME(mimeType string) bool {
	subtype, ok := strings.CutPrefix(mimeType, "image/")
	if !ok || subtype == "" || len(mimeType) > 100 {
		return false
	}
	for i := 0; i < len(subtype); i++ {
		if !isMIMESubtypeChar(subtype[i]) {
			return false
		}
	}
	return true
}

func isMIMESubtypeChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '+' || c == '-'
}

func validStdBase64(data string) bool {
	if len(data) == 0 || len(data)%4 != 0 {
		return false
	}
	prefixLen := len(data) - 4
	for i := 0; i < prefixLen; i++ {
		if !isStdBase64AlphabetChar(data[i]) {
			return false
		}
	}
	// Reject CR/LF and malformed padding in the final quartet explicitly:
	// base64.StdEncoding.Strict() still ignores CR/LF during decoding.
	c0, c1, c2, c3 := data[prefixLen], data[prefixLen+1], data[prefixLen+2], data[prefixLen+3]
	if !isStdBase64AlphabetChar(c0) || !isStdBase64AlphabetChar(c1) {
		return false
	}
	if c2 == '=' {
		if c3 != '=' {
			return false
		}
	} else if !isStdBase64AlphabetChar(c2) || (!isStdBase64AlphabetChar(c3) && c3 != '=') {
		return false
	}
	var tail [3]byte
	_, err := base64.StdEncoding.Strict().Decode(tail[:], []byte(data[prefixLen:]))
	return err == nil
}

func isStdBase64AlphabetChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/'
}

func validFileID(id string) bool {
	rest, ok := strings.CutPrefix(id, "file_")
	if !ok || rest == "" || len(id) > maxSourceRef-len(fileURIPrefix) {
		return false
	}
	for i := 0; i < len(rest); i++ {
		if !isFileIDChar(rest[i]) {
			return false
		}
	}
	return true
}

func isFileIDChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func isRetryableBlobStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func clampBlobRetryDelay(d time.Duration) time.Duration {
	if d < 0 {
		return 0
	}
	if maxBlobRetryDelay > 0 && d > maxBlobRetryDelay {
		return maxBlobRetryDelay
	}
	return d
}

func isASCIIUnsignedDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func blobRetryAfter(header http.Header) (time.Duration, bool) {
	if msRaw := strings.TrimSpace(header.Get("x-ms-retry-after-ms")); msRaw != "" {
		if ms, err := strconv.ParseUint(msRaw, 10, 64); err == nil {
			maxMS := uint64(math.MaxInt64 / int64(time.Millisecond))
			if ms > maxMS {
				ms = maxMS
			}
			return clampBlobRetryDelay(time.Duration(ms) * time.Millisecond), true
		} else if isASCIIUnsignedDigits(msRaw) {
			return clampBlobRetryDelay(time.Duration(math.MaxInt64)), true
		}
	}
	value := strings.TrimSpace(header.Get("Retry-After"))
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil {
		maxSec := uint64(math.MaxInt64 / int64(time.Second))
		if seconds > maxSec {
			seconds = maxSec
		}
		return clampBlobRetryDelay(time.Duration(seconds) * time.Second), true
	} else if isASCIIUnsignedDigits(value) {
		return clampBlobRetryDelay(time.Duration(math.MaxInt64)), true
	}
	if at, err := http.ParseTime(value); err == nil {
		return clampBlobRetryDelay(max(at.Sub(nowFunc()), 0)), true
	}
	return 0, false
}

func backoff(base time.Duration, attempt int) time.Duration {
	raw := base << (attempt - 1)
	return time.Duration(float64(raw) * (0.9 + 0.2*rand.Float64()))
}

func defaultSleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func setAll(doc *document, pairs ...any) error {
	for i := 0; i+1 < len(pairs); i += 2 {
		path, ok := pairs[i].(string)
		if !ok {
			return fmt.Errorf("openaivideo: invalid field path %T", pairs[i])
		}
		if err := doc.Set(path, pairs[i+1]); err != nil {
			return fmt.Errorf("openaivideo: build request field %s: %w", path, err)
		}
	}
	return nil
}
