package ops

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type opsSwitchTrendRepoProbe struct {
	*opsRepoMock
	deadlineRemaining time.Duration
}

func (p *opsSwitchTrendRepoProbe) GetSwitchTrend(
	ctx context.Context,
	_ *domain.OpsDashboardFilter,
	_ int,
) (*domain.OpsThroughputTrendResponse, error) {
	if deadline, ok := ctx.Deadline(); ok {
		p.deadlineRemaining = time.Until(deadline)
	}
	return &domain.OpsThroughputTrendResponse{}, nil
}

func TestGetSwitchTrendBoundsSlowQuery(t *testing.T) {
	repo := &opsSwitchTrendRepoProbe{opsRepoMock: &opsRepoMock{}}
	svc := &OpsService{opsRepo: repo}
	start := time.Now().UTC().Add(-5 * time.Hour)
	_, err := svc.GetSwitchTrend(context.Background(), &domain.OpsDashboardFilter{
		StartTime: start,
		EndTime:   start.Add(5 * time.Hour),
		QueryMode: domain.OpsQueryModeRaw,
	}, 300)
	if err != nil {
		t.Fatalf("GetSwitchTrend() error = %v", err)
	}
	if repo.deadlineRemaining <= 4*time.Second || repo.deadlineRemaining > 5*time.Second {
		t.Fatalf("query deadline remaining = %s, want bounded near 5s", repo.deadlineRemaining)
	}
}
