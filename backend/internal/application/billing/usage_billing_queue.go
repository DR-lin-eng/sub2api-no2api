package billing

import (
	"errors"
)

var (
	ErrUsageBillingQueueUnavailable    = errors.New("usage billing queue is unavailable")
	ErrUsageBillingQueueFilterInvalid  = errors.New("usage billing queue filter is invalid")
	ErrUsageBillingQueueJobNotFound    = errors.New("usage billing queue job not found")
	ErrUsageBillingDeadLetterNotFound  = errors.New("usage billing dead letter not found")
	ErrUsageBillingAdminReasonRequired = errors.New("usage billing admin action reason is required")
	ErrUsageBillingDeadLetterInvalid   = errors.New("usage billing dead letter payload is invalid")
)
