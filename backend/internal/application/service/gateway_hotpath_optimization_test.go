package service

import (
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
)

func resetGatewayHotpathStatsForTest() {
	appbilling.WindowCostPrefetchCacheHitTotal.Store(0)
	appbilling.WindowCostPrefetchCacheMissTotal.Store(0)
	appbilling.WindowCostPrefetchBatchSQLTotal.Store(0)
	appbilling.WindowCostPrefetchFallbackTotal.Store(0)
	appbilling.WindowCostPrefetchErrorTotal.Store(0)

	appbilling.UserGroupRateCacheHitTotal.Store(0)
	appbilling.UserGroupRateCacheMissTotal.Store(0)
	appbilling.UserGroupRateCacheLoadTotal.Store(0)
	appbilling.UserGroupRateCacheSFSharedTotal.Store(0)
	appbilling.UserGroupRateCacheFallbackTotal.Store(0)

	appbilling.ModelsListCacheHitTotal.Store(0)
	appbilling.ModelsListCacheMissTotal.Store(0)
	appbilling.ModelsListCacheStoreTotal.Store(0)
}
