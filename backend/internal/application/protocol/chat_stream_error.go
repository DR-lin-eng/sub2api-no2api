package protocol

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/gin-gonic/gin"
)

func SSEStarted(c *gin.Context) bool {
	return c != nil && c.Writer != nil && c.Writer.Written() &&
		strings.HasPrefix(strings.ToLower(c.Writer.Header().Get("Content-Type")), "text/event-stream")
}

// WriteChatCompletionsStreamError terminates a committed SSE response without
// appending an unreadable JSON body or replacing its already-sent HTTP status.
func WriteChatCompletionsStreamError(c *gin.Context, status int, errType, message string) {
	ops.MarkResponseCommitted(c)
	ops.MarkOpsStreamError(c, errType, message, status)
	payload, err := json.Marshal(gin.H{"error": gin.H{"type": errType, "message": message}})
	if err == nil {
		_, _ = fmt.Fprintf(c.Writer, "data: %s\n\n", payload)
		c.Writer.Flush()
	}
}
