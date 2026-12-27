package gateway

import (
	"strings"
	"sync"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Normal text deltas never allocate an image counter. The existing counter
// de-duplicates terminal snapshots and keeps the largest reported count.
type compatImages struct {
	*gatewayprotocol.OpenAIImageOutputCounter
}

func mayReportImages(payload string) bool {
	return strings.Contains(payload, "image") || strings.Contains(payload, "\\u00") || strings.Contains(payload, "\"data\"")
}

func (i *compatImages) observe(payload string) {
	if mayReportImages(payload) {
		i.add(payload)
	}
}

func (i *compatImages) add(payload string) {
	if i.OpenAIImageOutputCounter == nil {
		i.OpenAIImageOutputCounter = gatewayprotocol.NewOpenAIImageOutputCounter()
	}
	i.AddSSEPayload(payload)
}

// The relay can return after its drain deadline while the reader is still
// handling a frame. Only the winner of activeHookTurn may take the counter.
type wsTurnImages struct {
	mu      sync.Mutex
	current compatImages
}

func (i *wsTurnImages) observe(payload string) {
	if !mayReportImages(payload) {
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.current.add(payload)
}

func (i *wsTurnImages) take(out *domain.OpenAIForwardResult) {
	i.mu.Lock()
	current := i.current
	i.current = compatImages{}
	i.mu.Unlock()
	current.apply(out)
}

func (i *compatImages) apply(out *domain.OpenAIForwardResult) {
	if out != nil && i.OpenAIImageOutputCounter != nil {
		out.ImageCount = i.BillableCount()
		out.ImageOutputSizes = i.Sizes()
	}
}
