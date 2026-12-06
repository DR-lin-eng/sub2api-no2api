package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// UsageBillingRequestLoadSource supplies process-local gateway pressure to the
// load-aware queue controller without making the durable repository depend on
// an HTTP implementation.
type UsageBillingRequestLoadSource interface {
	InFlightRequests() int64
}

// UsageBillingWorkerLoadSource supplies the pre-persistence usage-worker
// backlog. The PostgreSQL queue remains the source of truth.
type UsageBillingWorkerLoadSource interface {
	UsageBillingWorkerBacklog() int64
}

// UsageBillingQueueLoadSink accepts optional runtime pressure sources after
// dependency construction. Implementations must tolerate nil sources.
type UsageBillingQueueLoadSink interface {
	SetUsageBillingRequestLoadSource(UsageBillingRequestLoadSource)
	SetUsageBillingWorkerLoadSource(UsageBillingWorkerLoadSource)
}

// UsageBillingQueueLoadSource is consumed by cluster heartbeats so each node's
// throughput and effective consumer count remain visible to operators.
type UsageBillingQueueLoadSource interface {
	UsageBillingQueueNodeStats() domain.UsageBillingQueueNodeStats
}

// UsageBillingQueueAdmin is an optional capability exposed only when the
// durable PostgreSQL queue is enabled.
type UsageBillingQueueAdmin interface {
	GetUsageBillingQueueSnapshot(context.Context) (*domain.UsageBillingQueueSnapshot, error)
	ListUsageBillingQueueJobs(context.Context, domain.UsageBillingQueueJobFilter) (*domain.UsageBillingQueueJobList, error)
	ListUsageBillingDeadLetters(context.Context, domain.UsageBillingQueueJobFilter) (*domain.UsageBillingDeadLetterList, error)
	RetryUsageBillingQueueJob(context.Context, domain.UsageBillingJobRetry) error
	ReplayUsageBillingDeadLetter(context.Context, domain.UsageBillingDeadLetterReplay) error
}
