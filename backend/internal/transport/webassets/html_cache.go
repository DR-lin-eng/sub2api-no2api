//go:build embed

package web

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

// Store a single immutable snapshot of all templates. Settings writes invalidate
// every region together. A short TTL picks up changes from other instances.
type HTMLCache struct {
	mu           sync.RWMutex
	page         *CachedHTML
	expires      time.Time
	baseHTMLHash string
}

type CachedHTML struct {
	Content  []byte
	ETag     string
	variants *frontendVariants
	retry    *CachedHTML
}

func NewHTMLCache() *HTMLCache { return &HTMLCache{} }

func (c *HTMLCache) SetBaseHTML(baseHTML []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.baseHTMLHash = htmlHash(baseHTML)
}

func (c *HTMLCache) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.page = nil
}

func (c *HTMLCache) Get() *CachedHTML {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.page == nil || !time.Now().Before(c.expires) {
		return nil
	}
	return c.page
}

func (c *HTMLCache) Set(html, settingsJSON []byte) {
	c.put(html, settingsJSON, nil)
}

func (c *HTMLCache) put(html, settingsJSON []byte, variants *frontendVariants) *CachedHTML {
	var retry *CachedHTML
	if variants != nil {
		if recovered := withRecovery(html, "", ""); recovered != nil {
			retry = newCachedHTML(recovered)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.page = &CachedHTML{Content: html, ETag: `"` + c.baseHTMLHash + "-" + htmlHash(settingsJSON) + `"`, variants: variants, retry: retry}
	c.expires = time.Now().Add(time.Minute)
	return c.page
}

func newCachedHTML(content []byte) *CachedHTML {
	return &CachedHTML{Content: content, ETag: `"` + htmlHash(content) + `"`}
}

func htmlHash(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:8])
}
