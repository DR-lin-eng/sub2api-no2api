package openaiws

import (
	"context"
	"time"
)

func (c *stubOpenAIWSSharedCache) GetOrCreateCodexSessionID(_ context.Context, key, candidate string, ttl time.Duration) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.getErr != nil {
		return "", c.getErr
	}
	if c.setErr != nil {
		return "", c.setErr
	}
	if c.states == nil {
		c.states = make(map[string]openAIWSSharedStateValue)
	}
	if value, found := c.states[key]; found && time.Now().Before(value.expiresAt) {
		candidate = value.value
	}
	c.states[key] = openAIWSSharedStateValue{value: candidate, expiresAt: time.Now().Add(ttl)}
	return candidate, nil
}
