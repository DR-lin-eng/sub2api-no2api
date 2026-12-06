package testutil

import (
	"context"
)

type OpenAIFailureCounterStub struct {
	Count        int64 `json:"-" yaml:"-"`
	ResetCalls   int   `json:"-" yaml:"-"`
	incrementErr error
}

func (c *OpenAIFailureCounterStub) IncrementOpenAIFailureCount(context.Context, int64) (int64, error) {
	if c.incrementErr != nil {
		return 0, c.incrementErr
	}
	c.Count++
	return c.Count, nil
}

func (c *OpenAIFailureCounterStub) ResetOpenAIFailureCount(context.Context, int64) error {
	c.Count = 0
	c.ResetCalls++
	return nil
}
