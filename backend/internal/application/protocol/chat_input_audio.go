package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/gin-gonic/gin"
)

func WriteChatInputAudioValidationError(c *gin.Context, err error) bool {
	var validationErr *apicompat.InputAudioValidationError
	if !errors.As(err, &validationErr) {
		return false
	}
	ops.MarkClientRequestError(c)
	if c.Writer.Written() && strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
		ops.MarkResponseCommitted(c)
		payload, _ := json.Marshal(gin.H{"error": gin.H{"type": "invalid_request_error", "message": err.Error()}})
		_, _ = fmt.Fprintf(c.Writer, "data: %s\n\n", payload)
		c.Writer.Flush()
	} else {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": err.Error()}})
	}
	return true
}
