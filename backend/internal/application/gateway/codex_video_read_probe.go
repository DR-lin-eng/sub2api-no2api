package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"golang.org/x/sync/singleflight"
)

const (
	OpenAIVideoReadToolUnsupportedReason  domain.GatewayFailureReason = "openai_video_read_tool_unsupported"
	OpenAIVideoReadToolUnsupportedMessage                             = "video_read is not available on the upstream ChatGPT account plan. The video_understanding tool is disabled for this workspace or subscription. Use an account with video support, such as ChatGPT Plus or Pro."
	videoToolCacheSize                                                = 2048
	videoToolProbeTimeout                                             = 15 * time.Second
)

type videoToolKey struct {
	accountID       int64
	principal, plan string
}

func videoToolIdentity(account *domain.Account) (videoToolKey, bool) {
	if account == nil || !account.IsOpenAIOAuth() {
		return videoToolKey{}, false
	}
	principal := strings.TrimSpace(account.GetChatGPTAccountID())
	if principal == "" {
		// Slim snapshots already carry the account namespace. Never copy tokens
		// or add principal credentials to scheduler metadata for this cache.
		principal, _ = strings.CutPrefix(account.CodexVirtualClientKey(), "chatgpt:")
	}
	plan := strings.ToLower(strings.TrimSpace(account.GetCredential("plan_type")))
	if strings.ContainsAny(plan, " -_") {
		plan = strings.Map(func(r rune) rune {
			switch r {
			case ' ', '-', '_':
				return -1
			}
			return r
		}, plan)
	}
	return videoToolKey{account.ID, principal, plan}, account.ID > 0 || principal != ""
}

func (k videoToolKey) needsProbe() bool {
	switch k.plan {
	case "", "plus", "chatgptplus", "pro", "chatgptpro", "promax":
		return false
	}
	return true
}

type videoToolEntry struct {
	supported bool
	expires   time.Time
}

// The counter lets video selectors bypass identity normalization and locking
// until a negative result exists. Expiry is always checked against the entry.
type videoToolCache struct {
	negatives  atomic.Int32
	mu         sync.Mutex
	generation uint64
	entries    map[videoToolKey]videoToolEntry
	fifo       []videoToolKey
	next       int
	flight     singleflight.Group
	slots      chan struct{}
}

func (c *videoToolCache) lookup(k videoToolKey, now time.Time) (supported, found bool, generation uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[k]
	return entry.supported, ok && now.Before(entry.expires), c.generation
}

func (c *videoToolCache) store(key videoToolKey, gen uint64, supported bool, now time.Time) {
	ttl := 15 * time.Minute
	if supported {
		ttl = 30 * time.Minute
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.generation != gen {
		return
	}
	if c.entries == nil {
		c.entries = make(map[videoToolKey]videoToolEntry)
	}
	// Refreshing an entry never evicts another account. At capacity, replace
	// just the oldest insertion instead of scanning or flushing the whole pool.
	old, exists := c.entries[key]
	delta := int32(0)
	if exists && !old.supported {
		delta--
	}
	if !exists {
		if len(c.fifo) < videoToolCacheSize {
			c.fifo = append(c.fifo, key)
		} else {
			if !c.entries[c.fifo[c.next]].supported {
				delta--
			}
			delete(c.entries, c.fifo[c.next])
			c.fifo[c.next] = key
			c.next = (c.next + 1) % videoToolCacheSize
		}
	}
	if !supported {
		delta++
	}
	c.entries[key] = videoToolEntry{supported, now.Add(ttl)}
	c.negatives.Add(delta)
}

func (c *videoToolCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	c.negatives.Store(0)
	c.entries = nil
	c.fifo = nil
	c.next = 0
}

func (s *OpenAIGatewayService) videoToolUnavailable(account *domain.Account) bool {
	if s.videoTools.negatives.Load() == 0 {
		return false
	}
	key, ok := videoToolIdentity(account)
	if !ok {
		return false
	}
	supported, found, _ := s.videoTools.lookup(key, time.Now())
	return found && !supported
}

func (s *OpenAIGatewayService) probeVideoTool(ctx context.Context, key videoToolKey, remote openaivideo.Remote) (bool, uint64, error) {
	c := &s.videoTools
	supported, found, gen := c.lookup(key, time.Now())
	if found {
		return supported, gen, nil
	}
	if !key.needsProbe() {
		return true, gen, nil
	}
	if err := ctx.Err(); err != nil {
		return false, gen, err
	}

	// Include the generation in both singleflight and publication. An edit
	// during a probe cannot enroll a newer request in the old flight.
	id := fmt.Sprintf("%d/%d/%q/%q", gen, key.accountID, key.principal, key.plan)
	result := c.flight.DoChan(id, func() (any, error) {
		if value, hit, current := c.lookup(key, time.Now()); hit && gen == current {
			return value, nil
		}
		c.mu.Lock()
		if c.slots == nil {
			c.slots = make(chan struct{}, openaivideo.DefaultMaxActiveReads)
		}
		slots := c.slots
		c.mu.Unlock()
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			return false, openaivideo.NewMemoryLimitError()
		}
		lease := s.VideoStore().NewWorkingLease()
		defer lease.ReleaseAll()
		probeCtx, cancel := context.WithTimeout(openaivideo.WithWorkingLease(context.Background(), lease), videoToolProbeTimeout)
		defer cancel()
		available, err := remote.ProbeVideoTool(probeCtx)
		if err != nil && !errors.Is(err, openaivideo.ErrVideoToolUnsupported) {
			return false, err
		}
		c.store(key, gen, available, time.Now())
		return available, nil
	})
	select {
	case <-ctx.Done():
		return false, gen, ctx.Err()
	case outcome := <-result:
		if outcome.Err != nil {
			return false, gen, outcome.Err
		}
		available, ok := outcome.Val.(bool)
		if !ok {
			return false, gen, errors.New("invalid video tool probe result")
		}
		return available, gen, ctx.Err()
	}
}

func videoToolUnsupportedFailover() *domain.UpstreamFailoverError {
	return &domain.UpstreamFailoverError{
		StatusCode: http.StatusUnprocessableEntity, Scope: domain.GatewayFailureScopeRequest,
		Reason: OpenAIVideoReadToolUnsupportedReason, NextAccountAction: domain.NextAccountRetry,
		ClientStatusCode: http.StatusUnprocessableEntity, ClientMessage: OpenAIVideoReadToolUnsupportedMessage,
	}
}
