package openaiws

import (
	"sync"
	"sync/atomic"
)

// OpenAIWSProcessMessageBudgetBytes bounds the sum of pending frame
// reservations. coder/websocket allocates a complete frame before returning
// from Read, so the reservation is acquired immediately after each read and
// held while the application consumes the frame. This bounds retained payloads
// and downstream copies across concurrent connections.
const OpenAIWSProcessMessageBudgetBytes int64 = 512 << 20

var openAIWSProcessMessageBytes atomic.Int64

func AcquireOpenAIWSMessageBudget(readLimit int64) (func(), bool) {
	if readLimit <= 0 {
		return func() {}, false
	}
	// Account for the WebSocket reader's payload and the first downstream or
	// bridge copy that commonly lives for the same turn.
	reservation := readLimit * 2
	if reservation < readLimit || reservation > OpenAIWSProcessMessageBudgetBytes {
		reservation = OpenAIWSProcessMessageBudgetBytes
	}
	for {
		current := openAIWSProcessMessageBytes.Load()
		if current > OpenAIWSProcessMessageBudgetBytes-reservation {
			return func() {}, false
		}
		if openAIWSProcessMessageBytes.CompareAndSwap(current, current+reservation) {
			var once sync.Once
			return func() { once.Do(func() { openAIWSProcessMessageBytes.Add(-reservation) }) }, true
		}
	}
}

func OpenAIWSProcessMessageBytesForTest() int64 { return openAIWSProcessMessageBytes.Load() }
