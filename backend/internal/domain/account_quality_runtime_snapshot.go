package domain

// AccountQualityRuntimeSnapshot records the non-secret execution profile that
// can explain differences between quality runs. It is stored privately in the
// artifact JSON and removed from the public quality projection.
type AccountQualityRuntimeSnapshot struct {
	RequestedModel                 string `json:"requested_model,omitempty"`
	MappedModel                    string `json:"mapped_model,omitempty"`
	UpstreamModel                  string `json:"upstream_model,omitempty"`
	ProbeTransport                 string `json:"probe_transport"`
	CodexFingerprintMode           string `json:"codex_fingerprint_mode,omitempty"`
	CodexFullSimulationActive      bool   `json:"codex_full_simulation_active"`
	CodexCLevelSimulationActive    bool   `json:"codex_c_level_simulation_active"`
	CodexExperimentalTransport     bool   `json:"codex_experimental_transport_active"`
	CodexContinuationMode          string `json:"codex_continuation_mode"`
	UserAgentSource                string `json:"user_agent_source"`
	TLSFingerprintConfigured       bool   `json:"tls_fingerprint_configured"`
	TLSFingerprintProfileID        int64  `json:"tls_fingerprint_profile_id,omitempty"`
	EgressMode                     string `json:"egress_mode"`
	ProxyID                        *int64 `json:"proxy_id,omitempty"`
	IPv6PoolID                     int64  `json:"ipv6_pool_id,omitempty"`
	AccountConcurrency             int    `json:"account_concurrency"`
	AccountWebSocketMode           string `json:"account_websocket_mode"`
	AccountRateLimitEnabled        bool   `json:"account_rate_limit_enabled"`
	AccountRateLimitBucketID       int64  `json:"account_rate_limit_bucket_account_id,omitempty"`
	AccountRateLimitRPM            int    `json:"account_rate_limit_rpm,omitempty"`
	AccountRateLimitBurst          int    `json:"account_rate_limit_burst,omitempty"`
	RequestIntegrityObserveEnabled bool   `json:"request_integrity_observe_enabled"`
	AccountRevisionUnixMicro       int64  `json:"account_revision_unix_micro,omitempty"`
	ConfigurationDigest            string `json:"configuration_digest"`
}
