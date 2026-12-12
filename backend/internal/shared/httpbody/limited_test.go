package httpbody

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

type failingReader struct{ done bool }

func (r *failingReader) Read(p []byte) (int, error) {
	if r.done {
		return 0, io.EOF
	}
	r.done = true
	copy(p, "partial")
	return len("partial"), errors.New("interrupted")
}

func TestReadAllLimited(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		limit       int64
		wantError   error
	}{
		{"empty", "", 0, nil},
		{"exact", "abc", 3, nil},
		{"one-over", "abcd", 3, ErrTooLarge},
		{"unknown-length", "abcdef", 6, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := ReadAllLimited(strings.NewReader(tc.input), tc.limit)
			if tc.wantError != nil {
				require.ErrorIs(t, err, tc.wantError)
				require.Nil(t, body)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.input, string(body))
		})
	}
	_, err := ReadAllLimited(&failingReader{}, 10)
	require.ErrorContains(t, err, "interrupted")
	_, err = ReadAllLimited(strings.NewReader("x"), -1)
	require.Error(t, err)
}

func TestLimitedDecodedBodyAndCancel(t *testing.T) {
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	_, err := writer.Write(bytes.Repeat([]byte("a"), 8192))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	require.Less(t, compressed.Len(), 1024)
	decoded, err := gzip.NewReader(&compressed)
	require.NoError(t, err)
	defer func() { require.NoError(t, decoded.Close()) }()
	body, err := ReadAllLimited(decoded, 1024)
	require.ErrorIs(t, err, ErrTooLarge)
	require.Nil(t, body)
	body, err = ReadAllLimited(iotest.ErrReader(context.Canceled), 1024)
	require.ErrorIs(t, err, context.Canceled)
	require.Nil(t, body)
}
