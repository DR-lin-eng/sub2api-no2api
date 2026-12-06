package testutil

import (
	"context"
	"sync"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type PriorityAdmissionCacheForTest struct {
	StubConcurrencyCacheForTest

	Mu                   sync.Mutex                               `json:"-" yaml:"-"`
	LegacyAcquireCalls   int                                      `json:"-" yaml:"-"`
	PriorityAcquireCalls int                                      `json:"-" yaml:"-"`
	PriorityRequests     []domain.PriorityAccountAdmissionRequest `json:"-" yaml:"-"`
	PriorityStatuses     []domain.PriorityAccountAdmissionStatus  `json:"-" yaml:"-"`
	PriorityErr          error                                    `json:"-" yaml:"-"`
	CancelledRequestIDs  []string                                 `json:"-" yaml:"-"`
	PriorityUserRequests []domain.PriorityUserAdmissionRequest    `json:"-" yaml:"-"`
	PriorityUserStatuses []domain.PriorityAccountAdmissionStatus  `json:"-" yaml:"-"`
	PriorityUserErr      error                                    `json:"-" yaml:"-"`
	CancelledUserIDs     []string                                 `json:"-" yaml:"-"`
}

func (c *PriorityAdmissionCacheForTest) AcquireAccountSlot(_ context.Context, _ int64, _ int, _ string) (bool, error) {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	c.LegacyAcquireCalls++
	return c.AcquireResult, c.AcquireErr
}

func (c *PriorityAdmissionCacheForTest) ReleaseAccountSlot(context.Context, int64, string) error {
	return c.releaseErr
}

func (c *PriorityAdmissionCacheForTest) CancelPriorityAccountWait(_ context.Context, _ int64, requestID string) error {
	c.Mu.Lock()
	c.CancelledRequestIDs = append(c.CancelledRequestIDs, requestID)
	c.Mu.Unlock()
	return nil
}

func (c *PriorityAdmissionCacheForTest) CancelPriorityUserWait(_ context.Context, _ int64, requestID string) error {
	c.Mu.Lock()
	c.CancelledUserIDs = append(c.CancelledUserIDs, requestID)
	c.Mu.Unlock()
	return nil
}

func (c *PriorityAdmissionCacheForTest) AcquirePriorityAccountSlot(_ context.Context, request domain.PriorityAccountAdmissionRequest) (domain.PriorityAccountAdmissionStatus, error) {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	c.PriorityAcquireCalls++
	c.PriorityRequests = append(c.PriorityRequests, request)
	if c.PriorityErr != nil {
		return domain.PriorityAccountAdmissionRejected, c.PriorityErr
	}
	if len(c.PriorityStatuses) == 0 {
		return domain.PriorityAccountAdmissionRejected, nil
	}
	status := c.PriorityStatuses[0]
	c.PriorityStatuses = c.PriorityStatuses[1:]
	return status, nil
}

func (c *PriorityAdmissionCacheForTest) AcquirePriorityUserSlot(_ context.Context, request domain.PriorityUserAdmissionRequest) (domain.PriorityAccountAdmissionStatus, error) {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	c.PriorityUserRequests = append(c.PriorityUserRequests, request)
	if c.PriorityUserErr != nil {
		return domain.PriorityAccountAdmissionRejected, c.PriorityUserErr
	}
	if len(c.PriorityUserStatuses) == 0 {
		return domain.PriorityAccountAdmissionRejected, nil
	}
	status := c.PriorityUserStatuses[0]
	c.PriorityUserStatuses = c.PriorityUserStatuses[1:]
	return status, nil
}
