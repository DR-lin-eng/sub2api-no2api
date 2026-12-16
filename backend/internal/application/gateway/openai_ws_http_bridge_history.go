package gateway

import (
	"errors"
	"sync/atomic"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	coderws "github.com/coder/websocket"
	"github.com/tidwall/gjson"
)

const (
	openAIWSBridgeHistoryLimit        = 64 << 20
	openAIWSBridgeProcessHistoryLimit = 512 << 20
	// Covers both sequences' slice entries and the collector's dedup state.
	openAIWSBridgeHistoryItemOverhead = 128
)

var openAIWSBridgeProcessHistoryBytes atomic.Int64

// Reservations belong to one connection. The bridge serializes callbacks
// and the duplex relay holds its history lock. Both use the same process cap.
type openAIWSBridgeHistoryBudget struct {
	bytes int64
}

func (b *openAIWSBridgeHistoryBudget) reserve(size int64) bool {
	if size > openAIWSBridgeHistoryLimit-b.bytes {
		return false
	}
	for {
		current := openAIWSBridgeProcessHistoryBytes.Load()
		if size > openAIWSBridgeProcessHistoryLimit-current {
			return false
		}
		if openAIWSBridgeProcessHistoryBytes.CompareAndSwap(current, current+size) {
			b.bytes += size
			return true
		}
	}
}

func (b *openAIWSBridgeHistoryBudget) reset() {
	b.release(b.bytes)
}

func (b *openAIWSBridgeHistoryBudget) release(size int64) {
	if size != 0 {
		openAIWSBridgeProcessHistoryBytes.Add(-size)
		b.bytes -= size
	}
}

func (b *openAIWSBridgeHistoryBudget) reserveInput(payload []byte) bool {
	input := gjson.Get(gatewayprotocol.RequestJSONReadOnlyString(payload), "input")
	if !input.Exists() {
		return true
	}
	size := int64(len(input.Raw))
	if size > openAIWSBridgeHistoryLimit-b.bytes {
		return false
	}
	if input.IsArray() {
		input.ForEach(func(_, _ gjson.Result) bool {
			size += openAIWSBridgeHistoryItemOverhead
			return size <= openAIWSBridgeHistoryLimit-b.bytes
		})
	} else {
		if input.Type == gjson.String {
			// Encoding a decoded string may expand HTML characters to escapes.
			size *= 6
		}
		size += openAIWSBridgeHistoryItemOverhead
	}
	return b.reserve(size)
}

func openAIWSBridgeHistoryCloseError() error {
	return openaiws.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater,
		"bridge replay history unavailable; reconnect and send full input",
		errors.New("openai websocket HTTP bridge replay history exceeded"))
}
