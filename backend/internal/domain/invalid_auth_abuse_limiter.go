package domain

import (
	"time"
)

type InvalidAuthAbuseHealth struct {
	Enabled       bool                  `json:"enabled"`
	Tracked       int64                 `json:"tracked"`
	Capacity      int64                 `json:"capacity"`
	Recorded      uint64                `json:"recorded"`
	Blocks        uint64                `json:"blocks"`
	Rejected      uint64                `json:"rejected"`
	Expired       uint64                `json:"expired"`
	Overflowed    uint64                `json:"overflowed"`
	GlobalBlocked uint64                `json:"global_blocked"`
	Cloudflare    InvalidAuthEdgeHealth `json:"cloudflare"`
}

// InvalidAuthEdgeHealth reports asynchronous edge-rule convergence without exposing credentials.
type InvalidAuthEdgeHealth struct {
	Enabled       bool                  `json:"enabled"`
	Mode          string                `json:"mode,omitempty"`
	Running       bool                  `json:"running"`
	QueueDepth    int                   `json:"queue_depth"`
	QueueCapacity int                   `json:"queue_capacity"`
	ActiveRules   int                   `json:"active_rules"`
	Enqueued      uint64                `json:"enqueued"`
	Applied       uint64                `json:"applied"`
	Released      uint64                `json:"released"`
	Failures      uint64                `json:"failures"`
	Dropped       uint64                `json:"dropped"`
	LastError     string                `json:"last_error,omitempty"`
	LastSuccessAt *time.Time            `json:"last_success_at,omitempty"`
	WAF           *InvalidAuthWAFHealth `json:"waf,omitempty"`
}

// InvalidAuthWAFHealth reports the cached Cloudflare WAF shard and analytics state.
type InvalidAuthWAFHealth struct {
	Hostname             string                         `json:"hostname"`
	Hostnames            []string                       `json:"hostnames"`
	HostnameStats        []InvalidAuthWAFHostnameHealth `json:"hostname_stats"`
	RuleCount            int                            `json:"rule_count"`
	SyncedEntries        int                            `json:"synced_entries"`
	OverflowEntries      int                            `json:"overflow_entries"`
	HostnameRequests24h  uint64                         `json:"hostname_requests_24h"`
	BlockedRequests24h   uint64                         `json:"blocked_requests_24h"`
	LastSyncedAt         *time.Time                     `json:"last_synced_at,omitempty"`
	AnalyticsUpdatedAt   *time.Time                     `json:"analytics_updated_at,omitempty"`
	AnalyticsWindowStart *time.Time                     `json:"analytics_window_start,omitempty"`
	AnalyticsError       string                         `json:"analytics_error,omitempty"`
}

type InvalidAuthWAFHostnameHealth struct {
	Hostname           string `json:"hostname"`
	Requests24h        uint64 `json:"requests_24h"`
	BlockedRequests24h uint64 `json:"blocked_requests_24h"`
}
