package domain

// Persisted account.extra keys shared by probe, scheduling and fixtures.
const (
	UpstreamBillingProbeExtraKey               = "upstream_billing_probe"
	UpstreamBillingProbeEnabledExtraKey        = "upstream_billing_probe_enabled"
	UpstreamBillingRateSyncEnabledExtraKey     = "upstream_billing_rate_sync_enabled"
	UpstreamBillingProbeSortMetadataVersionKey = "_sort_metadata_version"
	UpstreamBillingProbePeakStartMinuteKey     = "_peak_start_minute"
	UpstreamBillingProbePeakEndMinuteKey       = "_peak_end_minute"
	UpstreamBillingProbeSortMetadataVersion    = 1
)
