// Package linebuffer shares the initial scanner scratch space across streams.
package linebuffer

import (
	"bufio"
	"io"
	"sync"
)

const initial = 64 << 10

type buffer [initial]byte

var pool = sync.Pool{New: func() any { return new(buffer) }}

// New returns a line scanner and its release function. Call release exactly
// once, after the last use of Scanner.Bytes. The pool never retains a grown
// buffer. Clear borrowed storage before it can serve a different request.
func New(r io.Reader, maxLine int) (*bufio.Scanner, func()) {
	scratch, ok := pool.Get().(*buffer)
	if !ok || scratch == nil {
		scratch = new(buffer)
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(scratch[:0:min(maxLine, initial)], maxLine)
	return scanner, func() { clear(scratch[:]); pool.Put(scratch) }
}
