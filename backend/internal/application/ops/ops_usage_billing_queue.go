package ops

import (
	"context"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *OpsService) GetUsageBillingQueueSnapshot(ctx context.Context) (*domain.UsageBillingQueueSnapshot, error) {
	if s == nil || s.usageBillingQueueAdmin == nil {
		return nil, appbilling.ErrUsageBillingQueueUnavailable
	}
	return s.usageBillingQueueAdmin.GetUsageBillingQueueSnapshot(ctx)
}

func (s *OpsService) ListUsageBillingQueueJobs(ctx context.Context, filter domain.UsageBillingQueueJobFilter) (*domain.UsageBillingQueueJobList, error) {
	if s == nil || s.usageBillingQueueAdmin == nil {
		return nil, appbilling.ErrUsageBillingQueueUnavailable
	}
	return s.usageBillingQueueAdmin.ListUsageBillingQueueJobs(ctx, filter)
}

func (s *OpsService) ListUsageBillingDeadLetters(ctx context.Context, filter domain.UsageBillingQueueJobFilter) (*domain.UsageBillingDeadLetterList, error) {
	if s == nil || s.usageBillingQueueAdmin == nil {
		return nil, appbilling.ErrUsageBillingQueueUnavailable
	}
	return s.usageBillingQueueAdmin.ListUsageBillingDeadLetters(ctx, filter)
}

func (s *OpsService) RetryUsageBillingQueueJob(ctx context.Context, input domain.UsageBillingJobRetry) error {
	if s == nil || s.usageBillingQueueAdmin == nil {
		return appbilling.ErrUsageBillingQueueUnavailable
	}
	return s.usageBillingQueueAdmin.RetryUsageBillingQueueJob(ctx, input)
}

func (s *OpsService) ReplayUsageBillingDeadLetter(ctx context.Context, input domain.UsageBillingDeadLetterReplay) error {
	if s == nil || s.usageBillingQueueAdmin == nil {
		return appbilling.ErrUsageBillingQueueUnavailable
	}
	return s.usageBillingQueueAdmin.ReplayUsageBillingDeadLetter(ctx, input)
}
