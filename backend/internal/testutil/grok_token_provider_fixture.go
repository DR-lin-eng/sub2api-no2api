package testutil

import (
	"context"
	"errors"
	"sync"
	"time"
)

type GrokTokenCacheForProviderTest struct {
	Token        string        `json:"-" yaml:"-"`
	SetKey       string        `json:"-" yaml:"-"`
	SetToken     string        `json:"-" yaml:"-"`
	SetTTL       time.Duration `json:"-" yaml:"-"`
	LockResult   bool          `json:"-" yaml:"-"`
	ReleaseCalls int           `json:"-" yaml:"-"`
	DeletedKeys  []string      `json:"-" yaml:"-"`
	DeleteErr    error         `json:"-" yaml:"-"`
	GetCalls     int           `json:"-" yaml:"-"`
	Mu           sync.Mutex    `json:"-" yaml:"-"`
}

func (c *GrokTokenCacheForProviderTest) GetAccessToken(context.Context, string) (string, error) {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	c.GetCalls++
	if c.Token == "" {
		return "", errors.New("not cached")
	}
	return c.Token, nil
}

func (c *GrokTokenCacheForProviderTest) SetAccessToken(_ context.Context, key string, token string, ttl time.Duration) error {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	c.SetKey = key
	c.SetToken = token
	c.SetTTL = ttl
	return nil
}

func (c *GrokTokenCacheForProviderTest) DeleteAccessToken(_ context.Context, key string) error {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	c.DeletedKeys = append(c.DeletedKeys, key)
	return c.DeleteErr
}

func (c *GrokTokenCacheForProviderTest) AcquireRefreshLock(context.Context, string, time.Duration) (bool, error) {
	return c.LockResult, nil
}

func (c *GrokTokenCacheForProviderTest) ReleaseRefreshLock(context.Context, string) error {
	c.ReleaseCalls++
	return nil
}
