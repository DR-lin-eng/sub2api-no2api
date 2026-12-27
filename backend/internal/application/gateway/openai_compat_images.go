package gateway

import (
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Normal text deltas never allocate an image counter. The existing counter
// de-duplicates terminal snapshots and keeps the largest reported count.
type compatImages struct {
	*gatewayprotocol.OpenAIImageOutputCounter
}

func (i *compatImages) observe(payload string) {
	if !strings.Contains(payload, "image") && !strings.Contains(payload, "\\u00") && !strings.Contains(payload, "\"data\"") {
		return
	}
	if i.OpenAIImageOutputCounter == nil {
		i.OpenAIImageOutputCounter = gatewayprotocol.NewOpenAIImageOutputCounter()
	}
	i.AddSSEData([]byte(payload))
}

func (i *compatImages) apply(out *domain.OpenAIForwardResult) {
	if out != nil && i.OpenAIImageOutputCounter != nil {
		out.ImageCount = i.BillableCount()
		out.ImageOutputSizes = i.Sizes()
	}
}
