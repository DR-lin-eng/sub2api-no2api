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

// Only the connection's bridge loop and its synchronous streaming callback
// access a reservation. The process budget is shared by all bridge sessions.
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
	if b.bytes != 0 {
		openAIWSBridgeProcessHistoryBytes.Add(-b.bytes)
		b.bytes = 0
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
