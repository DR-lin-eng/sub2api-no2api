package openaiws

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func OpenAIWSStateStoreIsProcessLocal(store ports.OpenAIWSStateStore) bool {
	local, ok := store.(*defaultOpenAIWSStateStore)
	return ok && local != nil && local.cache == nil
}
