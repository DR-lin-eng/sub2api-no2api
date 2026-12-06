package domain

import (
	"time"
)

const (
	GrokQuotaUpstreamTimeout = 20 * time.Second
	GrokQuotaProbeInput      = "hi"
	GrokQuotaDefaultModel    = GrokDefaultResponsesModel
	GrokBillingExtraKey      = "grok_billing_snapshot"
	GrokBillingMaxAttempts   = 2
	GrokBillingRetryDelay    = 100 * time.Millisecond
)
