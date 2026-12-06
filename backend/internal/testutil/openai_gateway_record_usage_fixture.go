package testutil

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

type OpenAIRecordUsageLogRepoStub struct {
	ports.UsageLogRepository

	Inserted   bool             `json:"-" yaml:"-"`
	Err        error            `json:"-" yaml:"-"`
	Calls      int              `json:"-" yaml:"-"`
	LastLog    *domain.UsageLog `json:"-" yaml:"-"`
	LastCtxErr error            `json:"-" yaml:"-"`
}

func (s *OpenAIRecordUsageLogRepoStub) Create(ctx context.Context, log *domain.UsageLog) (bool, error) {
	s.Calls++
	s.LastLog = log
	s.LastCtxErr = ctx.Err()
	return s.Inserted, s.Err
}
