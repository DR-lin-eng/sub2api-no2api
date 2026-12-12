package linebuffer

import (
	"bufio"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLineBound(t *testing.T) {
	for _, length := range []int{1, initial - 1, initial + 1, initial * 2} {
		reader := strings.NewReader(strings.Repeat("a", length) + "\n")
		scanner, release := New(reader, initial*2)
		if length == initial*2 {
			require.False(t, scanner.Scan())
			require.ErrorIs(t, scanner.Err(), bufio.ErrTooLong)
		} else {
			require.True(t, scanner.Scan())
			require.Len(t, scanner.Bytes(), length)
		}
		release()
	}
}

func BenchmarkScanner(b *testing.B) {
	input := strings.Repeat("data: sample-event\n\n", 32)
	b.Run("fresh", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			scanner := bufio.NewScanner(strings.NewReader(input))
			scanner.Buffer(make([]byte, 0, initial), 16<<20)
			for scanner.Scan() {
			}
			if scanner.Err() != nil {
				b.Fatal(scanner.Err())
			}
		}
	})
	b.Run("reuse", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			scanner, release := New(strings.NewReader(input), 16<<20)
			for scanner.Scan() {
			}
			if scanner.Err() != nil {
				b.Fatal(scanner.Err())
			}
			release()
		}
	})
}
