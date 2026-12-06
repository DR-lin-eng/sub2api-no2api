package testutil

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type OpenAIOAuthQuotaAutoEnableRepoStub struct {
	MockAccountRepoForGemini
	Account        *domain.Account `json:"-" yaml:"-"`
	EnableSingle   bool            `json:"-" yaml:"-"`
	EnableBatchIDs []int64         `json:"-" yaml:"-"`
	SingleCalls    int             `json:"-" yaml:"-"`
	BatchCalls     int             `json:"-" yaml:"-"`
	LastBatchLimit int             `json:"-" yaml:"-"`
	LastBatchNow   time.Time       `json:"-" yaml:"-"`
}

func (r *OpenAIOAuthQuotaAutoEnableRepoStub) GetByID(context.Context, int64) (*domain.Account, error) {
	return r.Account, nil
}

func (r *OpenAIOAuthQuotaAutoEnableRepoStub) AutoEnableOpenAIOAuthAccountsAfterQuotaReset(_ context.Context, now time.Time, limit int) ([]int64, error) {
	r.BatchCalls++
	r.LastBatchNow = now
	r.LastBatchLimit = limit
	return r.EnableBatchIDs, nil
}

func (r *OpenAIOAuthQuotaAutoEnableRepoStub) AutoEnableOpenAIOAuthAccountIfMarked(context.Context, int64) (bool, error) {
	r.SingleCalls++
	if r.EnableSingle && r.Account != nil {
		r.Account.Schedulable = true
		delete(r.Account.Extra, domain.AccountSchedulingDisabledReasonExtraKey)
		delete(r.Account.Extra, domain.AccountAutoEnableSourceExtraKey)
		delete(r.Account.Extra, domain.AccountAutoEnableAtExtraKey)
	}
	return r.EnableSingle, nil
}
