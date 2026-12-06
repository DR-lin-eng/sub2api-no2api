package protocol

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
)

func OpenAIImagesEndpointFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	enabled, ok := ctx.Value(ctxkey.OpenAIImagesEndpoint).(bool)
	return ok && enabled
}
