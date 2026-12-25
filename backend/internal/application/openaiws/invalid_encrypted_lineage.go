package openaiws

import (
	"sync"
	"time"
)

const (
	invalidEncryptedMaxScopes   = 4096
	invalidEncryptedMaxDigests  = 65536
	invalidEncryptedMaxPerScope = 512
)

// InvalidEncryptedScope isolates rejected opaque content by principal and
// upstream account. An empty Session permits an identified item to be shared
// across that principal's threads on the same account.
type InvalidEncryptedScope struct {
	GroupID   int64
	APIKeyID  int64
	AccountID int64
	Session   string
}

// InvalidEncryptedLineage is a process-local recovery cache. Digest expiry is
// independent, so activity on one thread cannot keep another rejection alive.
// A full cache skips admission and leaves ordinary upstream recovery available.
type InvalidEncryptedLineage struct {
	mu          sync.Mutex
	scopes      map[InvalidEncryptedScope]map[string]time.Time
	digests     int
	nextCleanup time.Time
}

func (s *InvalidEncryptedLineage) Mark(scope InvalidEncryptedScope, digests []string, ttl time.Duration) {
	s.markAt(scope, digests, ttl, time.Now())
}

func (s *InvalidEncryptedLineage) markAt(scope InvalidEncryptedScope, digests []string, ttl time.Duration, now time.Time) {
	if s == nil || scope.APIKeyID <= 0 || scope.AccountID <= 0 || len(digests) == 0 || ttl <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !now.Before(s.nextCleanup) {
		s.cleanup(now)
		s.nextCleanup = now.Add(time.Minute)
	}
	entries := s.scopes[scope]
	expires := now.Add(ttl)
	for _, digest := range digests {
		if digest == "" {
			continue
		}
		if previous, exists := entries[digest]; exists {
			if expires.After(previous) {
				entries[digest] = expires
			}
			continue
		}
		if len(entries) >= invalidEncryptedMaxPerScope || s.digests >= invalidEncryptedMaxDigests {
			continue
		}
		if entries == nil {
			if len(s.scopes) >= invalidEncryptedMaxScopes {
				return
			}
			if s.scopes == nil {
				s.scopes = make(map[InvalidEncryptedScope]map[string]time.Time)
			}
			entries = make(map[string]time.Time)
			s.scopes[scope] = entries
		}
		entries[digest] = expires
		s.digests++
	}
}

// Get returns a caller-owned union of account and session rejections.
func (s *InvalidEncryptedLineage) Get(scope InvalidEncryptedScope) map[string]struct{} {
	return s.getAt(scope, time.Now())
}

func (s *InvalidEncryptedLineage) getAt(scope InvalidEncryptedScope, now time.Time) map[string]struct{} {
	if s == nil || scope.APIKeyID <= 0 || scope.AccountID <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var result map[string]struct{}
	appendScope := func(key InvalidEncryptedScope) {
		entries := s.scopes[key]
		for digest, expires := range entries {
			if !now.Before(expires) {
				delete(entries, digest)
				s.digests--
				continue
			}
			if result == nil {
				result = make(map[string]struct{})
			}
			result[digest] = struct{}{}
		}
		if len(entries) == 0 {
			delete(s.scopes, key)
		}
	}
	if scope.Session != "" {
		appendScope(scope)
	}
	scope.Session = ""
	appendScope(scope)
	return result
}

func (s *InvalidEncryptedLineage) cleanup(now time.Time) {
	for scope, entries := range s.scopes {
		for digest, expires := range entries {
			if !now.Before(expires) {
				delete(entries, digest)
				s.digests--
			}
		}
		if len(entries) == 0 {
			delete(s.scopes, scope)
		}
	}
}
