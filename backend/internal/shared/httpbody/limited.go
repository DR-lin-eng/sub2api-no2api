// Package httpbody bounds non-streaming responses after transport decompression.
package httpbody

import (
	"errors"
	"fmt"
	"io"
	"math"
)

var ErrTooLarge = errors.New("upstream response body too large")

// ReadAllLimited rejects oversized or truncated input without returning partial data.
func ReadAllLimited(reader io.Reader, maxBytes int64) ([]byte, error) {
	if reader == nil {
		return nil, errors.New("response body is nil")
	}
	if maxBytes < 0 || maxBytes == math.MaxInt64 {
		return nil, fmt.Errorf("invalid response body limit %d", maxBytes)
	}
	body, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("%w: limit=%d", ErrTooLarge, maxBytes)
	}
	return body, nil
}
