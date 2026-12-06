package grok

import (
	"time"
)

const (
	GrokPaymentRequiredCooldown = 30 * time.Minute
	GrokPaymentRequiredReason   = "grok payment required"
)
