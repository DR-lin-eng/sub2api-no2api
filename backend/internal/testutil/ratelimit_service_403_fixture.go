package testutil

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type RuntimeBlockRecorder struct {
	Accounts   []*domain.Account `json:"-" yaml:"-"`
	Until      []time.Time       `json:"-" yaml:"-"`
	Reasons    []string          `json:"-" yaml:"-"`
	ClearedIDs []int64           `json:"-" yaml:"-"`
}

func (r *RuntimeBlockRecorder) BlockAccountScheduling(account *domain.Account, until time.Time, reason string) {
	r.Accounts = append(r.Accounts, account)
	r.Until = append(r.Until, until)
	r.Reasons = append(r.Reasons, reason)
}

func (r *RuntimeBlockRecorder) ClearAccountSchedulingBlock(accountID int64) {
	r.ClearedIDs = append(r.ClearedIDs, accountID)
}
