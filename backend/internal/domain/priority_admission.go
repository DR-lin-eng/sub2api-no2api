package domain

import (
	"time"
)

type PriorityAccountAdmissionStatus int64

// PriorityAccountAdmissionRequest is consumed atomically by the Redis cache.
// Register=false is the scheduler fast path: it may take an idle slot but can
// never jump ahead of an existing queue.
type PriorityAccountAdmissionRequest struct {
	AccountID      int64
	MaxConcurrency int
	MaxWaiting     int
	Tier           RequestSchedulingTier
	RequestID      string
	WaitTimeout    time.Duration
	Register       bool
}

type PriorityUserAdmissionRequest struct {
	UserID         int64
	MaxConcurrency int
	MaxWaiting     int
	Tier           RequestSchedulingTier
	RequestID      string
	WaitTimeout    time.Duration
	Register       bool
}
