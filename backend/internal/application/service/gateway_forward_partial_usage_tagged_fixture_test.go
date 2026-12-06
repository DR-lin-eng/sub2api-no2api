//go:build unit || benchmark || schedulerfixture

package service

import (
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

func newForwardPartialUsageServiceForTest(upstream *anthropicHTTPUpstreamRecorder) *GatewayService {
	cfg := &config.Config{Gateway: config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}}
	return newGatewayForComposition(GatewayCompositionFixture{cfg: cfg, httpUpstream: upstream, rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(nil, nil, nil, nil, nil)), deferredService: nilcontract.Normalize[GatewayLastUsedScheduler](&DeferredService{})})
}

func newAnthropicOAuthAccountForPartialUsageTest() *Account {
	return &Account{
		ID:          501,
		Name:        "anthropic-oauth-partial-usage",
		Platform:    PlatformAnthropic,
		Type:        AccountTypeOAuth,
		Concurrency: 1,
		Credentials: map[string]any{"access_token": "oauth-token"},
		Status:      StatusActive,
		Schedulable: true,
	}
}
