package settings

import (
	"sync/atomic"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/websearch"
)

// webSearchManagerPtr stores *websearch.Manager atomically for concurrent safety.
var WebSearchManagerPtr atomic.Pointer[websearch.Manager]

// SetWebSearchManager wires the websearch.Manager into the gateway (goroutine-safe).
func SetWebSearchManager(m *websearch.Manager) {
	WebSearchManagerPtr.Store(m)
}
