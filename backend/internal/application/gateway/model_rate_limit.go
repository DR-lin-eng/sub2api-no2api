package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
)

func WithOpenAIImagesEndpoint(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxkey.OpenAIImagesEndpoint, true)
}
