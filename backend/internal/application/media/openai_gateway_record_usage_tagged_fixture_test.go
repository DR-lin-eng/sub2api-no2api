//go:build unit || benchmark || schedulerfixture

package media

import (
	"context"
	"testing"
	"time"

	background "github.com/DR-lin-eng/sub2api-no2api/internal/application/background"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gateway "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

type openAIRecordUsageBillingRepoStub struct {
	ports.UsageBillingRepository

	result     *domain.UsageBillingApplyResult
	err        error
	calls      int
	lastCmd    *domain.UsageBillingCommand
	lastCtxErr error
}

func (s *openAIRecordUsageBillingRepoStub) Apply(ctx context.Context, cmd *domain.UsageBillingCommand) (*domain.UsageBillingApplyResult, error) {
	s.calls++
	s.lastCmd = cmd
	s.lastCtxErr = ctx.Err()
	if s.err != nil {
		return nil, s.err
	}
	if s.result != nil {
		return s.result, nil
	}
	return &domain.UsageBillingApplyResult{Applied: true}, nil
}

func newOpenAITokenImageChannelPricingResolverForTest(t *testing.T, groupID int64, model string) *appbilling.ModelPricingResolver {
	t.Helper()
	inputPrice := 3e-6
	outputPrice := 15e-6
	imageOutputPrice := 15e-6
	cache := testutil.NewChannelFixture()
	cache.PricingByGroupModel[testutil.ChannelModelKey{GroupID: groupID, Model: model}] = &domain.ChannelModelPricing{
		BillingMode:      domain.BillingModeToken,
		InputPrice:       &inputPrice,
		OutputPrice:      &outputPrice,
		ImageOutputPrice: &imageOutputPrice,
	}
	cache.ChannelByGroupID[groupID] = &domain.Channel{ID: groupID, Status: domain.StatusActive}
	cache.GroupPlatform[groupID] = ""
	cache.LoadedAt = time.Now()
	var cs *routing.ChannelService
	cs = newTestChannelServiceFromFixture(cache)
	return appbilling.NewModelPricingResolver(cs, appbilling.NewBillingService(&config.Config{}, nil))
}

type openAIRecordUsageUserRepoStub struct {
	ports.UserRepository

	deductCalls int
	deductErr   error
	lastAmount  float64
	lastCtxErr  error
}

func (s *openAIRecordUsageUserRepoStub) SetBalance(ctx context.Context, id int64, value float64) (domain.BalanceChange, error) {
	panic("unexpected SetBalance call")
}

func (s *openAIRecordUsageUserRepoStub) DeductBalance(ctx context.Context, id int64, amount float64) error {
	s.deductCalls++
	s.lastAmount = amount
	s.lastCtxErr = ctx.Err()
	return s.deductErr
}

func (s *openAIRecordUsageUserRepoStub) AdjustBalance(ctx context.Context, id int64, delta float64) (domain.BalanceChange, error) {
	panic("unexpected AdjustBalance call")
}

type openAIRecordUsageSubRepoStub struct {
	ports.UserSubscriptionRepository

	incrementCalls int
	incrementErr   error
	lastCtxErr     error
}

func (s *openAIRecordUsageSubRepoStub) IncrementUsage(ctx context.Context, id int64, costUSD float64) error {
	s.incrementCalls++
	s.lastCtxErr = ctx.Err()
	return s.incrementErr
}

func newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo ports.UsageLogRepository, billingRepo ports.UsageBillingRepository, userRepo ports.UserRepository, subRepo ports.UserSubscriptionRepository, rateRepo ports.UserGroupRateRepository, resolvers ...gateway.GatewayModelPricingResolver) *gateway.OpenAIGatewayService {
	cfg := &config.Config{}
	cfg.Default.RateMultiplier = 1.1
	var resolver gateway.GatewayModelPricingResolver
	if len(resolvers) > 0 {
		resolver = resolvers[0]
	}
	return newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{usageLogRepo: usageRepo, usageBillingRepo: billingRepo, userRepo: userRepo, userSubRepo: subRepo, userGroupRateRepo: rateRepo, cfg: cfg, billingService: appbilling.NewBillingService(cfg, nil), billingCacheService: &appbilling.BillingCacheService{}, deferredService: &background.DeferredService{}, resolver: resolver})
}
