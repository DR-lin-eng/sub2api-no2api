package service

import appdashboard "github.com/DR-lin-eng/sub2api-no2api/internal/application/dashboard"

// Compatibility names retain the pre-migration application API.
type DashboardAggregationService = appdashboard.DashboardAggregationService

type DashboardRecurringScheduler = appdashboard.DashboardRecurringScheduler

type DashboardService = appdashboard.DashboardService

type DashboardSnapshotFilters = appdashboard.DashboardSnapshotFilters

type DashboardSnapshotQuery = appdashboard.DashboardSnapshotQuery

type DashboardSnapshotResult = appdashboard.DashboardSnapshotResult

var ErrDashboardBackfillDisabled = appdashboard.ErrDashboardBackfillDisabled

var ErrDashboardBackfillTooLarge = appdashboard.ErrDashboardBackfillTooLarge

var ErrDashboardStatsCacheMiss = appdashboard.ErrDashboardStatsCacheMiss

var NewDashboardAggregationService = appdashboard.NewDashboardAggregationService

var NewDashboardService = appdashboard.NewDashboardService

var ProvideDashboardAggregationService = appdashboard.ProvideDashboardAggregationService
