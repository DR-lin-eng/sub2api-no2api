package service

import redeem "github.com/DR-lin-eng/sub2api-no2api/internal/application/redeem"

// Compatibility names retain the pre-migration application API.
type GenerateCodesRequest = redeem.GenerateCodesRequest

var GenerateRedeemCode = redeem.GenerateRedeemCode

var NewRedeemService = redeem.NewRedeemService

type RedeemAffiliateAccrual = redeem.RedeemAffiliateAccrual

type RedeemBillingCacheInvalidator = redeem.RedeemBillingCacheInvalidator

type RedeemCodeBatchUpdateInput = redeem.RedeemCodeBatchUpdateInput

type RedeemCodeBatchUpdateResult = redeem.RedeemCodeBatchUpdateResult

type RedeemCodeResponse = redeem.RedeemCodeResponse

type RedeemInflationRecorder = redeem.RedeemInflationRecorder

type RedeemInflationResolver = redeem.RedeemInflationResolver

type RedeemService = redeem.RedeemService

type RedeemSubscriptionManager = redeem.RedeemSubscriptionManager
