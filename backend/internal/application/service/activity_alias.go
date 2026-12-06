package service

import activityapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/activitycenter/usecase"

// Compatibility names retain the pre-migration application API.
type ActivityRedeemInflationRegistrar = activityapp.ActivityRedeemInflationRegistrar

type ActivityRewardBillingCache = activityapp.ActivityRewardBillingCache

type ActivityRewardSettings = activityapp.ActivityRewardSettings

type ActivityRewardSubscriptions = activityapp.ActivityRewardSubscriptions

var ProvideActivityCenterService = activityapp.ProvideActivityCenterService
