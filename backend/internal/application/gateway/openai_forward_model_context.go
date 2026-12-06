package gateway

import (
	"context"
	"strings"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

// WithOpenAIForwardModel records the channel-mapped model that Forward sees.
// The scheduler uses it for both upstream channel restrictions and account
// capability checks. The original client model remains the billing/sticky
// identity; this context only describes the model sent upstream.
func WithOpenAIForwardModel(ctx context.Context, model string, useCompactModelMapping bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, appscheduler.OpenAIForwardModelContextKey{}, appscheduler.OpenAIForwardModel{
		Model:                  model,
		UseCompactModelMapping: useCompactModelMapping,
	})
}

func StampOpenAIResponsesUpstreamEndpoint(c *gin.Context, result *domain.OpenAIForwardResult) {
	const endpoint = "/v1/responses"
	SetActualOpenAIUpstreamEndpoint(c, endpoint)
	if result != nil && strings.TrimSpace(result.UpstreamEndpoint) == "" {
		result.UpstreamEndpoint = endpoint
	}
}
