package domain

import (
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

var (
	ErrCloudflareIngressUnavailable = infraerrors.ServiceUnavailable(
		"CLOUDFLARE_INGRESS_UNAVAILABLE",
		"Cloudflare ingress settings runtime is unavailable",
	)
	ErrCloudflareIngressCredentialsBusy = infraerrors.Conflict(
		"CLOUDFLARE_INGRESS_CREDENTIALS_BUSY",
		"disable Cloudflare edge blocking and wait for queued and active rules to reach zero before changing credentials",
	)
)

type CloudflareIngressSettingsView struct {
	Enabled                  bool     `json:"enabled"`
	Mode                     string   `json:"mode"`
	ZoneID                   string   `json:"zone_id"`
	APITokenConfigured       bool     `json:"api_token_configured"`
	WAFHostname              string   `json:"waf_hostname"`
	WAFHostnames             []string `json:"waf_hostnames"`
	WAFRuleIDs               []string `json:"waf_rule_ids"`
	WAFSyncIntervalSeconds   int      `json:"waf_sync_interval_seconds"`
	AnalyticsIntervalSeconds int      `json:"analytics_interval_seconds"`
	RequestTimeoutSeconds    int      `json:"request_timeout_seconds"`
	QueueCapacity            int      `json:"queue_capacity"`
	MaxActiveRules           int      `json:"max_active_rules"`
	ReconcileIntervalSeconds int      `json:"reconcile_interval_seconds"`
}

type UpdateCloudflareIngressSettingsInput struct {
	Enabled                  bool     `json:"enabled"`
	Mode                     string   `json:"mode"`
	ZoneID                   string   `json:"zone_id"`
	APIToken                 string   `json:"api_token"`
	WAFHostname              string   `json:"waf_hostname"`
	WAFHostnames             []string `json:"waf_hostnames"`
	WAFRuleIDs               []string `json:"waf_rule_ids"`
	WAFSyncIntervalSeconds   int      `json:"waf_sync_interval_seconds"`
	AnalyticsIntervalSeconds int      `json:"analytics_interval_seconds"`
	RequestTimeoutSeconds    int      `json:"request_timeout_seconds"`
	QueueCapacity            int      `json:"queue_capacity"`
	MaxActiveRules           int      `json:"max_active_rules"`
	ReconcileIntervalSeconds int      `json:"reconcile_interval_seconds"`
}

// CloudflareIngressSettings is the complete in-process configuration. APIToken
// is never serialized into an HTTP response; the admin API uses the separate
// view and update types below.
type CloudflareIngressSettings struct {
	Enabled                  bool
	Mode                     string
	ZoneID                   string
	APIToken                 string
	WAFHostname              string
	WAFHostnames             []string
	WAFRuleIDs               []string
	WAFSyncIntervalSeconds   int
	AnalyticsIntervalSeconds int
	RequestTimeoutSeconds    int
	QueueCapacity            int
	MaxActiveRules           int
	ReconcileIntervalSeconds int
}
