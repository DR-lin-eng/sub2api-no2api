package service

import (
	"context"
	"fmt"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
	"golang.org/x/sync/errgroup"
)

type DashboardSnapshotFilters struct {
	UserID                int64
	APIKeyID              int64
	AccountID             int64
	GroupID               int64
	Model                 string
	RequestType           *int16
	Stream                *bool
	BillingType           *int8
	UpstreamModelMismatch *bool
}

type DashboardSnapshotQuery struct {
	StartTime   time.Time
	EndTime     time.Time
	Granularity string
	Filters     DashboardSnapshotFilters

	IncludeStats      bool
	IncludeTrend      bool
	IncludeModels     bool
	IncludeGroups     bool
	IncludeUsersTrend bool
	IncludeRanking    bool
	UsersTrendLimit   int
	UsersTrendMetric  string
	RankingLimit      int
}

type DashboardSnapshotResult struct {
	Stats        *usagestats.DashboardStats
	Trend        []usagestats.TrendDataPoint
	Models       []usagestats.ModelStat
	Groups       []usagestats.GroupStat
	UserInsights *usagestats.DashboardUserInsights
}

type dashboardUserInsightsRepository interface {
	GetDashboardUserInsights(context.Context, time.Time, time.Time, string, int, int, string) (*usagestats.DashboardUserInsights, error)
}

func (s *DashboardService) GetDashboardUserInsights(ctx context.Context, startTime, endTime time.Time, granularity string, trendLimit, rankingLimit int, trendMetric string) (*usagestats.DashboardUserInsights, error) {
	if repo, ok := s.usageRepo.(dashboardUserInsightsRepository); ok {
		insights, err := repo.GetDashboardUserInsights(ctx, startTime, endTime, granularity, trendLimit, rankingLimit, trendMetric)
		if err != nil {
			return nil, fmt.Errorf("get dashboard user insights: %w", err)
		}
		return insights, nil
	}

	trend, err := s.GetUserUsageTrend(ctx, startTime, endTime, granularity, trendLimit, trendMetric)
	if err != nil {
		return nil, err
	}
	ranking, err := s.GetUserSpendingRanking(ctx, startTime, endTime, rankingLimit)
	if err != nil {
		return nil, err
	}
	return &usagestats.DashboardUserInsights{Trend: trend, Ranking: *ranking}, nil
}

// GetDashboardSnapshot builds the admin dashboard read model with independent queries in parallel.
func (s *DashboardService) GetDashboardSnapshot(ctx context.Context, query DashboardSnapshotQuery) (*DashboardSnapshotResult, error) {
	result := &DashboardSnapshotResult{}
	g, queryCtx := errgroup.WithContext(ctx)
	filters := query.Filters

	if query.IncludeStats {
		g.Go(func() error {
			stats, err := s.GetDashboardStats(queryCtx)
			if err != nil {
				return fmt.Errorf("get dashboard statistics: %w", err)
			}
			result.Stats = stats
			return nil
		})
	}
	if query.IncludeTrend {
		g.Go(func() error {
			trend, err := s.GetUsageTrendWithUsageFilters(queryCtx, query.StartTime, query.EndTime, query.Granularity, usagestats.UsageLogFilters{
				UserID: filters.UserID, APIKeyID: filters.APIKeyID, AccountID: filters.AccountID, GroupID: filters.GroupID,
				Model: filters.Model, RequestType: filters.RequestType, Stream: filters.Stream, BillingType: filters.BillingType,
				UpstreamModelMismatch: filters.UpstreamModelMismatch,
			})
			if err != nil {
				return err
			}
			result.Trend = trend
			return nil
		})
	}
	if query.IncludeModels {
		g.Go(func() error {
			models, err := s.GetModelStatsWithUsageFiltersBySource(queryCtx, query.StartTime, query.EndTime, usagestats.UsageLogFilters{
				UserID: filters.UserID, APIKeyID: filters.APIKeyID, AccountID: filters.AccountID, GroupID: filters.GroupID,
				Model: filters.Model, RequestType: filters.RequestType, Stream: filters.Stream, BillingType: filters.BillingType,
				UpstreamModelMismatch: filters.UpstreamModelMismatch,
			}, usagestats.ModelSourceRequested)
			if err != nil {
				return err
			}
			result.Models = models
			return nil
		})
	}
	if query.IncludeGroups {
		g.Go(func() error {
			groups, err := s.GetGroupStatsWithUsageFilters(queryCtx, query.StartTime, query.EndTime, usagestats.UsageLogFilters{
				UserID: filters.UserID, APIKeyID: filters.APIKeyID, AccountID: filters.AccountID, GroupID: filters.GroupID,
				Model: filters.Model, RequestType: filters.RequestType, Stream: filters.Stream, BillingType: filters.BillingType,
				UpstreamModelMismatch: filters.UpstreamModelMismatch,
			})
			if err != nil {
				return err
			}
			result.Groups = groups
			return nil
		})
	}
	if query.IncludeUsersTrend || query.IncludeRanking {
		g.Go(func() error {
			insights, err := s.GetDashboardUserInsights(queryCtx, query.StartTime, query.EndTime, query.Granularity, query.UsersTrendLimit, query.RankingLimit, query.UsersTrendMetric)
			if err != nil {
				return err
			}
			result.UserInsights = insights
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}
	return result, nil
}
