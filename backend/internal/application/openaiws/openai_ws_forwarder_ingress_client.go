package openaiws

import (
	"context"
	"time"
)

func NewOpenAIWSDownstreamWriteContext(
	controlCtx context.Context,
	hooks *OpenAIWSIngressHooks,
	timeout time.Duration,
) (context.Context, context.CancelFunc) {
	writeParent := controlCtx
	if hooks != nil && hooks.ClientLifecycleContext != nil {
		writeParent = hooks.ClientLifecycleContext
	}
	if writeParent == nil {
		writeParent = context.Background()
	}
	return context.WithTimeout(writeParent, timeout)
}

func SkipFirstOpenAIWSBeforeTurnHook(hooks *OpenAIWSIngressHooks) *OpenAIWSIngressHooks {
	if hooks == nil || hooks.BeforeTurn == nil {
		return hooks
	}
	cloned := *hooks
	original := hooks.BeforeTurn
	cloned.BeforeTurn = func(turn int) error {
		if turn == 1 {
			return nil
		}
		return original(turn)
	}
	return &cloned
}
