package domain

import (
	"time"
)

const (
	// GeminiExplicitCacheUpstreamCredentialKey opts a third-party Gemini API key
	// upstream into explicit cachedContents support.
	GeminiExplicitCacheUpstreamCredentialKey = "explicit_cache_upstream"
	// GeminiExplicitCacheUpstreamMaxTTLCredentialKey caps the TTL that upstream accepts.
	GeminiExplicitCacheUpstreamMaxTTLCredentialKey = "explicit_cache_upstream_max_ttl_seconds"

	GeminiCachedContentDefaultMaxTTL      = 24 * time.Hour
	GeminiCachedContentDefaultMaxActive   = 100
	GeminiCachedContentCreateMaxAttempts  = 3
	GeminiCachedContentCreateMaxSelection = 16
	GeminiCachedContentPersistTimeout     = 15 * time.Second
	GeminiCachedContentMutationTimeout    = GeminiCachedContentUpstreamTimeout + 2*GeminiCachedContentPersistTimeout
	GeminiCachedContentPageTokenPrefix    = "b:"
	GeminiOfficialAPIHost                 = "generativelanguage.googleapis.com"
)

// GeminiExplicitCacheUpstreamEnabled reports the third-party upstream opt-in.
func (a *Account) GeminiExplicitCacheUpstreamEnabled() bool {
	if a == nil || a.Type != AccountTypeAPIKey || a.Credentials == nil {
		return false
	}
	enabled, _ := a.Credentials[GeminiExplicitCacheUpstreamCredentialKey].(bool)
	return enabled
}

// GeminiCachedAccountSelection contains the account and the existing slot
// release callback required by an explicit-cache upstream attempt.
type GeminiCachedAccountSelection struct {
	Account     *Account `json:"-" yaml:"-"`
	Acquired    bool     `json:"-" yaml:"-"`
	ReleaseFunc func()   `json:"-" yaml:"-"`
}
