package testutil

import (
	"context"
	"time"
)

type AntigravityCompatTokenCache struct {
	Token string `json:"-" yaml:"-"`
}

func (c *AntigravityCompatTokenCache) GetAccessToken(context.Context, string) (string, error) {
	return c.Token, nil
}

func (c *AntigravityCompatTokenCache) SetAccessToken(context.Context, string, string, time.Duration) error {
	return nil
}

func (c *AntigravityCompatTokenCache) DeleteAccessToken(context.Context, string) error {
	return nil
}

func (c *AntigravityCompatTokenCache) AcquireRefreshLock(context.Context, string, time.Duration) (bool, error) {
	return true, nil
}

func (c *AntigravityCompatTokenCache) ReleaseRefreshLock(context.Context, string) error {
	return nil
}
