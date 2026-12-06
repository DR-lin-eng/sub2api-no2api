package service

import affiliate "github.com/DR-lin-eng/sub2api-no2api/internal/application/affiliate"

// Compatibility names retain the pre-migration application API.
type AffiliateBalanceCacheInvalidator = affiliate.AffiliateBalanceCacheInvalidator

const AffiliateCodeMaxLength = affiliate.AffiliateCodeMaxLength

const AffiliateCodeMinLength = affiliate.AffiliateCodeMinLength

type AffiliateDashboardQuery = affiliate.AffiliateDashboardQuery

type AffiliateDetail = affiliate.AffiliateDetail

type AffiliateRefundRepository = affiliate.AffiliateRefundRepository

type AffiliateService = affiliate.AffiliateService

type AffiliateSettingsReader = affiliate.AffiliateSettingsReader

var NewAffiliateService = affiliate.NewAffiliateService
