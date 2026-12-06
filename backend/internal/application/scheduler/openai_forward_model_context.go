package scheduler

import (
	"context"
	"strings"
)

type OpenAIForwardModelContextKey struct{}

type OpenAIForwardModel struct {
	Model                  string `json:"-" yaml:"-"`
	UseCompactModelMapping bool   `json:"-" yaml:"-"`
}

func OpenAIForwardModelFromContext(ctx context.Context) (OpenAIForwardModel, bool) {
	if ctx == nil {
		return OpenAIForwardModel{}, false
	}
	model, ok := ctx.Value(OpenAIForwardModelContextKey{}).(OpenAIForwardModel)
	return model, ok
}

func OpenAIRequestModelForSupport(ctx context.Context, requestedModel string) string {
	if forwardModel, ok := OpenAIForwardModelFromContext(ctx); ok {
		if model := strings.TrimSpace(forwardModel.Model); model != "" {
			return model
		}
	}
	return strings.TrimSpace(requestedModel)
}
