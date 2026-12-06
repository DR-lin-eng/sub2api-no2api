package accounts

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

type compositeAccountRuntimeStateCleaner struct {
	usageCache               *UsageCache
	openAIGatewayService     GatewayAccountRuntimeStatePurger
	antigravityTokenProvider AntigravityRuntimeStatePurger
	rateLimitService         AccountRateRuntimeCleaner
}

func ProvideAccountRuntimeStateCleaner(
	usageCache *UsageCache,
	openAIGatewayService GatewayAccountRuntimeStatePurger,
	antigravityTokenProvider AntigravityRuntimeStatePurger,
	rateLimitService AccountRateRuntimeCleaner,
) ports.AccountRuntimeStateCleaner {
	openAIGatewayService = nilcontract.Normalize(openAIGatewayService)
	antigravityTokenProvider = nilcontract.Normalize(antigravityTokenProvider)
	rateLimitService = nilcontract.Normalize(rateLimitService)
	cleaner := &compositeAccountRuntimeStateCleaner{
		usageCache:               usageCache,
		openAIGatewayService:     openAIGatewayService,
		antigravityTokenProvider: antigravityTokenProvider,
		rateLimitService:         rateLimitService,
	}
	if rateLimitService != nil {
		rateLimitService.SetAccountRuntimeStateCleaner(cleaner)
	}
	return cleaner
}

func (c *compositeAccountRuntimeStateCleaner) DeleteAccountRuntimeState(accountID int64) {
	if c == nil || accountID <= 0 {
		return
	}
	if c.usageCache != nil {
		c.usageCache.DeleteAccount(accountID)
	}
	if c.openAIGatewayService != nil {
		c.openAIGatewayService.DeleteAccountRuntimeState(accountID)
	}
	if c.antigravityTokenProvider != nil {
		c.antigravityTokenProvider.DeleteAccountRuntimeState(accountID)
	}
	if c.rateLimitService != nil {
		c.rateLimitService.DeleteAccountRuntimeState(accountID)
	}
}

type AntigravityRuntimeStatePurger interface{ DeleteAccountRuntimeState(int64) }

type AccountRateRuntimeCleaner interface {
	DeleteAccountRuntimeState(int64)
	SetAccountRuntimeStateCleaner(ports.AccountRuntimeStateCleaner)
}

// GatewayAccountRuntimeStatePurger is the gateway cleanup capability consumed here.
type GatewayAccountRuntimeStatePurger interface{ DeleteAccountRuntimeState(int64) }
