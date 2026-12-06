package service

import appgroups "github.com/DR-lin-eng/sub2api-no2api/internal/application/groups"

// Compatibility names retain the pre-migration application API.
type GroupCapacityService = appgroups.GroupCapacityService

type GroupConcurrencyReader = appgroups.GroupConcurrencyReader

type GroupService = appgroups.GroupService

var GroupUsageDate = appgroups.GroupUsageDate

var GroupUsageTimezoneName = appgroups.GroupUsageTimezoneName

var GroupUsageTodayStart = appgroups.GroupUsageTodayStart

var GroupUsageYesterdayStart = appgroups.GroupUsageYesterdayStart

var NewGroupCapacityService = appgroups.NewGroupCapacityService

var NewGroupService = appgroups.NewGroupService

var NormalizeProfitControlConfig = appgroups.NormalizeProfitControlConfig

var ParseGroupUsageDate = appgroups.ParseGroupUsageDate

var ValidateProfitControlConfig = appgroups.ValidateProfitControlConfig
