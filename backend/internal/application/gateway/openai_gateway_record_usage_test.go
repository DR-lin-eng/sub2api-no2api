package gateway

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	background "github.com/DR-lin-eng/sub2api-no2api/internal/application/background"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type openAIRecordUsageAccountRepoStub struct {
	ports.AccountRepository
	account *domain.Account
	calls   int
}

func (s *openAIRecordUsageAccountRepoStub) GetByID(_ context.Context, _ int64) (*domain.Account, error) {
	s.calls++
	return s.account, nil
}

func TestOpenAIGatewayServiceRecordUsage_RejectsNilInput(t *testing.T) {
	svc := &OpenAIGatewayService{}
	require.Error(t, svc.RecordUsage(context.Background(), nil))
	require.Error(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{}))
}

func TestRecordCyberPolicyUsageLog_BillsRealUpstreamTokens(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	usage := domain.OpenAIUsage{InputTokens: 1200, OutputTokens: 300}

	// 流式 cyber：上游 response.failed 报告了真实 token，须按真实 token 计费并扣费，
	// 与 WS cyber / 正常请求口径一致（不再是 tokens=0 免费行）。
	svc.RecordCyberPolicyUsageLog(context.Background(), CyberPolicyUsageInput{
		APIKey:          &domain.APIKey{ID: 2, User: &domain.User{ID: 1}},
		Account:         &domain.Account{ID: 3},
		RequestID:       "rid-cyber-stream",
		Model:           "gpt-5.1",
		Stream:          true,
		InputTokens:     1200,
		OutputTokens:    300,
		ReasoningTokens: reasoningCount(250),
	})

	require.Equal(t, 1, usageRepo.Calls)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "gpt-5.1", usageRepo.LastLog.Model)
	require.Equal(t, 1200, usageRepo.LastLog.InputTokens)
	require.Equal(t, 300, usageRepo.LastLog.OutputTokens)
	require.Equal(t, reasoningCount(250), usageRepo.LastLog.ReasoningTokens)
	require.Equal(t, domain.RequestTypeCyberBlocked, usageRepo.LastLog.RequestType, "cyber 行须标 request_type=cyber")
	require.True(t, usageRepo.LastLog.Stream, "cyber 不覆盖真实 stream 字段")

	expected := expectedOpenAICost(t, svc, "gpt-5.1", usage, 1.1)
	require.Greater(t, usageRepo.LastLog.ActualCost, 0.0, "流式 cyber 有真实 token，须计费")
	require.InDelta(t, expected.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
	require.Equal(t, 1, userRepo.deductCalls, "按真实 token 扣费，与 WS/正常请求一致")
	require.InDelta(t, expected.ActualCost, userRepo.lastAmount, 1e-12)
}

func TestRecordCyberPolicyUsageLog_NonStreamZeroTokensZeroCost(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	// 非流式直接拒：上游未报 token，mark token 为 0 → cost 自然为 0，仍写一条 cyber 行（可见）。
	svc.RecordCyberPolicyUsageLog(context.Background(), CyberPolicyUsageInput{
		APIKey:    &domain.APIKey{ID: 2, User: &domain.User{ID: 1}},
		Account:   &domain.Account{ID: 3},
		RequestID: "rid-cyber-400",
		Model:     "gpt-5.1",
		Stream:    false,
	})

	require.Equal(t, 1, usageRepo.Calls)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, 0, usageRepo.LastLog.InputTokens)
	require.Equal(t, 0, usageRepo.LastLog.OutputTokens)
	require.Zero(t, usageRepo.LastLog.TotalCost)
	require.Equal(t, domain.RequestTypeCyberBlocked, usageRepo.LastLog.RequestType)
}

func TestRecordCyberPolicyUsageLog_SkipsWhenIncomplete(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)

	acct := &domain.Account{ID: 3}
	svc.RecordCyberPolicyUsageLog(context.Background(), CyberPolicyUsageInput{Account: acct, Model: "gpt-5"})                                            // APIKey nil
	svc.RecordCyberPolicyUsageLog(context.Background(), CyberPolicyUsageInput{APIKey: &domain.APIKey{ID: 2}, Account: acct, Model: "gpt-5"})             // User nil
	svc.RecordCyberPolicyUsageLog(context.Background(), CyberPolicyUsageInput{APIKey: &domain.APIKey{ID: 2, User: &domain.User{ID: 1}}, Model: "gpt-5"}) // Account nil
	svc.RecordCyberPolicyUsageLog(context.Background(), CyberPolicyUsageInput{APIKey: &domain.APIKey{ID: 2, User: &domain.User{ID: 1}}, Account: acct})  // Model 空
	require.Equal(t, 0, usageRepo.Calls, "APIKey/User/Account 缺失或 Model 空时跳过，不记不扣费")
}

type openAIRecordUsageAPIKeyQuotaStub struct {
	quotaCalls          int
	rateLimitCalls      int
	err                 error
	lastAmount          float64
	lastQuotaCtxErr     error
	lastRateLimitCtxErr error
}

func (s *openAIRecordUsageAPIKeyQuotaStub) UpdateQuotaUsed(ctx context.Context, apiKeyID int64, cost float64) error {
	s.quotaCalls++
	s.lastAmount = cost
	s.lastQuotaCtxErr = ctx.Err()
	return s.err
}

func (s *openAIRecordUsageAPIKeyQuotaStub) UpdateRateLimitUsage(ctx context.Context, apiKeyID int64, cost float64) error {
	s.rateLimitCalls++
	s.lastAmount = cost
	s.lastRateLimitCtxErr = ctx.Err()
	return s.err
}

type openAIUserGroupRateRepoStub struct {
	ports.UserGroupRateRepository

	rate  *float64
	err   error
	calls int
}

func (s *openAIUserGroupRateRepoStub) GetByUserAndGroup(ctx context.Context, userID, groupID int64) (*float64, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return s.rate, nil
}

func i64p(v int64) *int64 {
	return &v
}

func TestOpenAIGatewayServiceRecordUsage_ZeroUsageStillWritesUsageLog(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: true}}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	quotaSvc := &openAIRecordUsageAPIKeyQuotaStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_zero_usage",
			Usage:     domain.OpenAIUsage{},
			Model:     "gpt-5.1",
			Duration:  time.Second,
		},
		APIKey:        &domain.APIKey{ID: 1000, Quota: 100, Group: &domain.Group{RateMultiplier: 1}},
		User:          &domain.User{ID: 2000},
		Account:       &domain.Account{ID: 3000, Type: domain.AccountTypeAPIKey},
		APIKeyService: quotaSvc,
	})

	require.NoError(t, err)
	require.Equal(t, 1, billingRepo.calls)
	require.Equal(t, 1, usageRepo.Calls)
	require.Equal(t, 0, userRepo.deductCalls)
	require.Equal(t, 0, subRepo.incrementCalls)
	require.Equal(t, 0, quotaSvc.quotaCalls)
	require.Equal(t, 0, quotaSvc.rateLimitCalls)

	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "resp_zero_usage", usageRepo.LastLog.RequestID)
	require.Zero(t, usageRepo.LastLog.InputTokens)
	require.Zero(t, usageRepo.LastLog.OutputTokens)
	require.Zero(t, usageRepo.LastLog.CacheCreationTokens)
	require.Zero(t, usageRepo.LastLog.CacheReadTokens)
	require.Zero(t, usageRepo.LastLog.ImageOutputTokens)
	require.Zero(t, usageRepo.LastLog.ImageCount)
	require.Zero(t, usageRepo.LastLog.InputCost)
	require.Zero(t, usageRepo.LastLog.OutputCost)
	require.Zero(t, usageRepo.LastLog.TotalCost)
	require.Zero(t, usageRepo.LastLog.ActualCost)

	require.NotNil(t, billingRepo.lastCmd)
	require.Zero(t, billingRepo.lastCmd.BalanceCost)
	require.Zero(t, billingRepo.lastCmd.SubscriptionCost)
	require.Zero(t, billingRepo.lastCmd.APIKeyQuotaCost)
	require.Zero(t, billingRepo.lastCmd.APIKeyRateLimitCost)
	require.Zero(t, billingRepo.lastCmd.AccountQuotaCost)
}

func TestOpenAIGatewayServiceRecordUsage_MissingPricingRecordsZeroCostUsageLog(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: true}}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	quotaSvc := &openAIRecordUsageAPIKeyQuotaStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_missing_pricing",
			Usage: domain.OpenAIUsage{
				InputTokens:  1200,
				OutputTokens: 300,
			},
			Model:    "pricing-missing-test-model",
			Duration: time.Second,
		},
		APIKey:        &domain.APIKey{ID: 1002, Quota: 100, Group: &domain.Group{RateMultiplier: 1}},
		User:          &domain.User{ID: 2002},
		Account:       &domain.Account{ID: 3002, Type: domain.AccountTypeAPIKey},
		APIKeyService: quotaSvc,
	})

	require.NoError(t, err)
	require.Equal(t, 1, billingRepo.calls)
	require.Equal(t, 1, usageRepo.Calls)
	require.Equal(t, 0, userRepo.deductCalls)
	require.Equal(t, 0, subRepo.incrementCalls)
	require.Equal(t, 0, quotaSvc.quotaCalls)
	require.Equal(t, 0, quotaSvc.rateLimitCalls)

	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "resp_missing_pricing", usageRepo.LastLog.RequestID)
	require.Equal(t, "pricing-missing-test-model", usageRepo.LastLog.Model)
	require.Equal(t, "pricing-missing-test-model", usageRepo.LastLog.RequestedModel)
	require.Equal(t, 1200, usageRepo.LastLog.InputTokens)
	require.Equal(t, 300, usageRepo.LastLog.OutputTokens)
	require.Zero(t, usageRepo.LastLog.TotalCost)
	require.Zero(t, usageRepo.LastLog.ActualCost)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeToken), *usageRepo.LastLog.BillingMode)

	require.NotNil(t, billingRepo.lastCmd)
	require.Zero(t, billingRepo.lastCmd.BalanceCost)
	require.Zero(t, billingRepo.lastCmd.SubscriptionCost)
	require.Zero(t, billingRepo.lastCmd.APIKeyQuotaCost)
	require.Zero(t, billingRepo.lastCmd.APIKeyRateLimitCost)
	require.Zero(t, billingRepo.lastCmd.AccountQuotaCost)
}

func TestOpenAIGatewayServiceRecordUsage_UsesUserSpecificGroupRate(t *testing.T) {
	groupID := int64(11)
	groupRate := 1.4
	userRate := 1.8
	usage := domain.OpenAIUsage{InputTokens: 15, OutputTokens: 4, CacheReadInputTokens: 3}

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	rateRepo := &openAIUserGroupRateRepoStub{rate: &userRate}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, rateRepo)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_user_group_rate",
			Usage:     usage,
			Model:     "gpt-5.1",
			Duration:  time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      1001,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				RateMultiplier: groupRate,
			},
		},
		User:    &domain.User{ID: 2001},
		Account: &domain.Account{ID: 3001},
	})

	require.NoError(t, err)
	require.Equal(t, 1, rateRepo.calls)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, userRate, usageRepo.LastLog.RateMultiplier)
	require.Equal(t, 12, usageRepo.LastLog.InputTokens)
	require.Equal(t, 3, usageRepo.LastLog.CacheReadTokens)

	expected := expectedOpenAICost(t, svc, "gpt-5.1", usage, userRate)
	require.InDelta(t, expected.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, expected.ActualCost, userRepo.lastAmount, 1e-12)
	require.Equal(t, 1, userRepo.deductCalls)
}

func TestOpenAIGatewayServiceRecordUsage_PeakRateAffectsTokenModeImageOutputTokens(t *testing.T) {
	groupID := int64(14)
	groupRate := 1.0
	usage := domain.OpenAIUsage{
		InputTokens:       1000,
		OutputTokens:      600,
		ImageOutputTokens: 100,
	}

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](newOpenAITokenImageChannelPricingResolverForTest(t, groupID, "gpt-5.1"))

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:  "resp_peak_image_tokens",
			Usage:      usage,
			Model:      "gpt-5.1",
			Duration:   time.Second,
			ImageCount: 1,
		},
		APIKey: &domain.APIKey{
			ID:      1004,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                 groupID,
				RateMultiplier:     groupRate,
				SubscriptionType:   "subscription",
				PeakRateEnabled:    true,
				PeakStart:          "00:00",
				PeakEnd:            "23:59",
				PeakRateMultiplier: 3.0,
			},
		},
		User:    &domain.User{ID: 2004},
		Account: &domain.Account{ID: 3004},
		// The peak window excludes 23:59, so do not depend on the wall clock.
		PricingAt: time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC),
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, 3.0, usageRepo.LastLog.RateMultiplier)
	require.Equal(t, usage.ImageOutputTokens, usageRepo.LastLog.ImageOutputTokens)

	expected, err := svc.billingService.CalculateCostUnified(appbilling.CostInput{
		Ctx:     context.Background(),
		Model:   "gpt-5.1",
		GroupID: i64p(groupID),
		Tokens: domain.UsageTokens{
			InputTokens:       usage.InputTokens,
			OutputTokens:      usage.OutputTokens,
			ImageOutputTokens: usage.ImageOutputTokens,
		},
		RateMultiplier: 1.0,
		Resolver:       svc.resolver,
	})
	require.NoError(t, err)
	expectedActual := expected.TotalCost * 3.0

	require.InDelta(t, expected.TotalCost, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, expected.ImageOutputCost, usageRepo.LastLog.ImageOutputCost, 1e-12)
	require.InDelta(t, expectedActual, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, expectedActual, userRepo.lastAmount, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_TokenImageBillingUsesIndependentMultiplierIssue4436(t *testing.T) {
	groupID := int64(4436)
	usage := domain.OpenAIUsage{
		InputTokens:       1000,
		ImageInputTokens:  100,
		OutputTokens:      600,
		ImageOutputTokens: 100,
	}

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{}, nil)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](newOpenAITokenImageChannelPricingResolverForTest(t, groupID, "gpt-image-2"))

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:  "resp_issue_4436",
			Usage:      usage,
			Model:      "gpt-image-2",
			Duration:   time.Second,
			ImageCount: 1,
		},
		APIKey: &domain.APIKey{
			ID:      14436,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                   groupID,
				RateMultiplier:       0.4,
				ImageRateIndependent: true,
				ImageRateMultiplier:  1.0,
			},
		},
		User:    &domain.User{ID: 24436},
		Account: &domain.Account{ID: 34436},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeToken), *usageRepo.LastLog.BillingMode)
	require.InDelta(t, 1.0, usageRepo.LastLog.RateMultiplier, 1e-12)

	textCost := usageRepo.LastLog.InputCost + usageRepo.LastLog.OutputCost +
		usageRepo.LastLog.CacheCreationCost + usageRepo.LastLog.CacheReadCost
	imageCost := usageRepo.LastLog.ImageInputCost + usageRepo.LastLog.ImageOutputCost
	expectedActual := textCost*0.4 + imageCost*1.0
	require.Greater(t, imageCost, 0.0)
	require.InDelta(t, expectedActual, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, expectedActual, userRepo.lastAmount, 1e-12)
	require.Equal(t, 1, userRepo.deductCalls)
}

func TestOpenAIGatewayServiceRecordUsage_IncludesEndpointMetadata(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	rateRepo := &openAIUserGroupRateRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, rateRepo)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_endpoint_metadata",
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 2,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey: &domain.APIKey{
			ID:    1002,
			Group: &domain.Group{RateMultiplier: 1},
		},
		User:             &domain.User{ID: 2002},
		Account:          &domain.Account{ID: 3002},
		InboundEndpoint:  " /v1/chat/completions ",
		UpstreamEndpoint: " /v1/responses ",
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.NotNil(t, usageRepo.LastLog.InboundEndpoint)
	require.Equal(t, "/v1/chat/completions", *usageRepo.LastLog.InboundEndpoint)
	require.NotNil(t, usageRepo.LastLog.UpstreamEndpoint)
	require.Equal(t, "/v1/responses", *usageRepo.LastLog.UpstreamEndpoint)
}

func TestOpenAIGatewayServiceRecordUsage_FallsBackToGroupDefaultRateOnResolverError(t *testing.T) {
	groupID := int64(12)
	groupRate := 1.6
	usage := domain.OpenAIUsage{InputTokens: 10, OutputTokens: 5, CacheReadInputTokens: 2}

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	rateRepo := &openAIUserGroupRateRepoStub{err: errors.New("db unavailable")}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, rateRepo)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_group_default_on_error",
			Usage:     usage,
			Model:     "gpt-5.1",
			Duration:  time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      1002,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				RateMultiplier: groupRate,
			},
		},
		User:    &domain.User{ID: 2002},
		Account: &domain.Account{ID: 3002},
	})

	require.NoError(t, err)
	require.Equal(t, 1, rateRepo.calls)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, groupRate, usageRepo.LastLog.RateMultiplier)

	expected := expectedOpenAICost(t, svc, "gpt-5.1", usage, groupRate)
	require.InDelta(t, expected.ActualCost, userRepo.lastAmount, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_FallsBackToGroupDefaultRateWhenResolverMissing(t *testing.T) {
	groupID := int64(13)
	groupRate := 1.25
	usage := domain.OpenAIUsage{InputTokens: 9, OutputTokens: 4, CacheReadInputTokens: 1}

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	svc.userGroupRateResolver = nil

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_group_default_nil_resolver",
			Usage:     usage,
			Model:     "gpt-5.1",
			Duration:  time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      1003,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				RateMultiplier: groupRate,
			},
		},
		User:    &domain.User{ID: 2003},
		Account: &domain.Account{ID: 3003},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, groupRate, usageRepo.LastLog.RateMultiplier)
}

func TestOpenAIGatewayServiceRecordUsage_DuplicateUsageLogSkipsBilling(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: false}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: false}}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_duplicate",
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 4,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 1004},
		User:    &domain.User{ID: 2004},
		Account: &domain.Account{ID: 3004},
	})

	require.NoError(t, err)
	require.Equal(t, 1, billingRepo.calls)
	require.Equal(t, 1, usageRepo.Calls)
	require.Equal(t, 0, userRepo.deductCalls)
	require.Equal(t, 0, subRepo.incrementCalls)
}

func TestOpenAIGatewayServiceRecordUsage_DuplicateBillingKeySkipsBillingWithRepo(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: false}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: false}}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	quotaSvc := &openAIRecordUsageAPIKeyQuotaStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_duplicate_billing_key",
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 4,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey: &domain.APIKey{
			ID:    10045,
			Quota: 100,
		},
		User:          &domain.User{ID: 20045},
		Account:       &domain.Account{ID: 30045},
		APIKeyService: quotaSvc,
	})

	require.NoError(t, err)
	require.Equal(t, 1, billingRepo.calls)
	require.Equal(t, 1, usageRepo.Calls)
	require.Equal(t, 0, userRepo.deductCalls)
	require.Equal(t, 0, subRepo.incrementCalls)
	require.Equal(t, 0, quotaSvc.quotaCalls)
}

func TestOpenAIGatewayServiceRecordUsage_BillsWhenUsageLogCreateReturnsError(t *testing.T) {
	usage := domain.OpenAIUsage{InputTokens: 8, OutputTokens: 4}
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: false, Err: errors.New("usage log batch state uncertain")}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_usage_log_error",
			Usage:     usage,
			Model:     "gpt-5.1",
			Duration:  time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10041},
		User:    &domain.User{ID: 20041},
		Account: &domain.Account{ID: 30041},
	})

	require.NoError(t, err)
	require.Equal(t, 1, usageRepo.Calls)
	require.Equal(t, 1, userRepo.deductCalls)
	require.Equal(t, 0, subRepo.incrementCalls)
}

func TestOpenAIGatewayServiceRecordUsage_UsageLogWriteErrorDoesNotSkipBilling(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: false, Err: appbilling.MarkUsageLogCreateNotPersisted(context.Canceled)}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	quotaSvc := &openAIRecordUsageAPIKeyQuotaStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_not_persisted",
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 4,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey: &domain.APIKey{
			ID:    10043,
			Quota: 100,
		},
		User:          &domain.User{ID: 20043},
		Account:       &domain.Account{ID: 30043},
		APIKeyService: quotaSvc,
	})

	require.NoError(t, err)
	require.Equal(t, 1, usageRepo.Calls)
	require.Equal(t, 1, userRepo.deductCalls)
	require.Equal(t, 0, subRepo.incrementCalls)
	require.Equal(t, 1, quotaSvc.quotaCalls)
}

func TestOpenAIGatewayServiceRecordUsage_BillingUsesDetachedContext(t *testing.T) {
	usage := domain.OpenAIUsage{InputTokens: 10, OutputTokens: 6, CacheReadInputTokens: 2}
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: false, Err: context.DeadlineExceeded}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	quotaSvc := &openAIRecordUsageAPIKeyQuotaStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	reqCtx, cancel := context.WithCancel(context.Background())
	cancel()

	err := svc.RecordUsage(reqCtx, &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_detached_billing_ctx",
			Usage:     usage,
			Model:     "gpt-5.1",
			Duration:  time.Second,
		},
		APIKey: &domain.APIKey{
			ID:    10042,
			Quota: 100,
		},
		User:          &domain.User{ID: 20042},
		Account:       &domain.Account{ID: 30042},
		APIKeyService: quotaSvc,
	})

	require.NoError(t, err)
	require.Equal(t, 1, userRepo.deductCalls)
	require.NoError(t, userRepo.lastCtxErr)
	require.Equal(t, 1, quotaSvc.quotaCalls)
	require.NoError(t, quotaSvc.lastQuotaCtxErr)
}

func TestOpenAIGatewayServiceRecordUsage_BillingRepoUsesDetachedContext(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: true}}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	reqCtx, cancel := context.WithCancel(context.Background())
	cancel()

	err := svc.RecordUsage(reqCtx, &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_detached_billing_repo_ctx",
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 4,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10046},
		User:    &domain.User{ID: 20046},
		Account: &domain.Account{ID: 30046},
	})

	require.NoError(t, err)
	require.Equal(t, 1, billingRepo.calls)
	require.NoError(t, billingRepo.lastCtxErr)
	require.Equal(t, 1, usageRepo.Calls)
	require.NoError(t, usageRepo.LastCtxErr)
}

func TestOpenAIGatewayServiceRecordUsage_BillingFingerprintIncludesRequestPayloadHash(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: true}}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)

	payloadHash := appbilling.HashUsageRequestPayload([]byte(`{"model":"gpt-5","input":"hello"}`))
	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "openai_payload_hash",
			Usage: domain.OpenAIUsage{
				InputTokens:  10,
				OutputTokens: 6,
			},
			Model:    "gpt-5",
			Duration: time.Second,
		},
		APIKey:             &domain.APIKey{ID: 501, Quota: 100},
		User:               &domain.User{ID: 601},
		Account:            &domain.Account{ID: 701},
		RequestPayloadHash: payloadHash,
	})
	require.NoError(t, err)
	require.NotNil(t, billingRepo.lastCmd)
	require.Equal(t, payloadHash, billingRepo.lastCmd.RequestPayloadHash)
}

func TestOpenAIGatewayServiceRecordUsage_UsesTrustedRequestIDForBillingAndUsageLog(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: true}}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	ctx := context.WithValue(context.Background(), ctxkey.UsageBillingRequestID, "req-local-fallback")
	err := svc.RecordUsage(ctx, &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "",
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 4,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10047},
		User:    &domain.User{ID: 20047},
		Account: &domain.Account{ID: 30047},
	})

	require.NoError(t, err)
	require.NotNil(t, billingRepo.lastCmd)
	require.Equal(t, "local:req-local-fallback", billingRepo.lastCmd.RequestID)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "local:req-local-fallback", usageRepo.LastLog.RequestID)
}

func TestOpenAIGatewayServiceRecordUsage_PrefersTrustedRequestIDOverCorrelationIDs(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: true}}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, "openai-client-stable-123")
	ctx = context.WithValue(ctx, ctxkey.RequestID, "req-local-ignored")
	ctx = context.WithValue(ctx, ctxkey.UsageBillingRequestID, "openai-server-123")
	err := svc.RecordUsage(ctx, &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "upstream-openai-volatile-456",
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 4,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10049},
		User:    &domain.User{ID: 20049},
		Account: &domain.Account{ID: 30049},
	})

	require.NoError(t, err)
	require.NotNil(t, billingRepo.lastCmd)
	require.Equal(t, "local:openai-server-123", billingRepo.lastCmd.RequestID)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "local:openai-server-123", usageRepo.LastLog.RequestID)
}

func TestOpenAIGatewayServiceRecordUsage_WSModeUsesTrustedTurnRequestID(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: true}}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, "openai-ws-connection-123")
	ctx = context.WithValue(ctx, ctxkey.UsageBillingRequestID, "server-ws-123:turn:2")
	err := svc.RecordUsage(ctx, &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:    "resp_openai_ws_turn_456",
			OpenAIWSMode: true,
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 4,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10050},
		User:    &domain.User{ID: 20050},
		Account: &domain.Account{ID: 30050},
	})

	require.NoError(t, err)
	require.NotNil(t, billingRepo.lastCmd)
	require.Equal(t, "local:server-ws-123:turn:2", billingRepo.lastCmd.RequestID)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "local:server-ws-123:turn:2", usageRepo.LastLog.RequestID)
}

func TestOpenAIGatewayServiceRecordUsage_GeneratesRequestIDWhenAllSourcesMissing(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: true}}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "",
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 4,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10050},
		User:    &domain.User{ID: 20050},
		Account: &domain.Account{ID: 30050},
	})

	require.NoError(t, err)
	require.NotNil(t, billingRepo.lastCmd)
	require.True(t, strings.HasPrefix(billingRepo.lastCmd.RequestID, "generated:"))
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, billingRepo.lastCmd.RequestID, usageRepo.LastLog.RequestID)
}

func TestOpenAIGatewayServiceRecordUsage_BillingErrorWritesUnsettledUsageLog(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{}
	billingErr := errors.New("billing tx failed")
	billingRepo := &openAIRecordUsageBillingRepoStub{err: billingErr}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_billing_fail",
			Usage: domain.OpenAIUsage{
				InputTokens:  8,
				OutputTokens: 4,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10048},
		User:    &domain.User{ID: 20048},
		Account: &domain.Account{ID: 30048},
	})

	require.ErrorIs(t, err, billingErr)
	require.Equal(t, 1, billingRepo.calls)
	require.Equal(t, 1, usageRepo.Calls)
	require.NotNil(t, usageRepo.LastLog)
	require.Greater(t, usageRepo.LastLog.InputCost, 0.0)
	require.Greater(t, usageRepo.LastLog.OutputCost, 0.0)
	require.Greater(t, usageRepo.LastLog.TotalCost, 0.0)
	require.Zero(t, usageRepo.LastLog.ActualCost)
}

func TestOpenAIGatewayServiceRecordUsage_UpdatesAPIKeyQuotaWhenConfigured(t *testing.T) {
	usage := domain.OpenAIUsage{InputTokens: 10, OutputTokens: 6, CacheReadInputTokens: 2}
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	quotaSvc := &openAIRecordUsageAPIKeyQuotaStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_quota_update",
			Usage:     usage,
			Model:     "gpt-5.1",
			Duration:  time.Second,
		},
		APIKey: &domain.APIKey{
			ID:    1005,
			Quota: 100,
		},
		User:          &domain.User{ID: 2005},
		Account:       &domain.Account{ID: 3005},
		APIKeyService: quotaSvc,
	})

	require.NoError(t, err)
	require.Equal(t, 1, quotaSvc.quotaCalls)
	require.Equal(t, 0, quotaSvc.rateLimitCalls)
	expected := expectedOpenAICost(t, svc, "gpt-5.1", usage, 1.1)
	require.InDelta(t, expected.ActualCost, quotaSvc.lastAmount, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_ClampsActualInputTokensToZero(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_clamp_actual_input",
			Usage: domain.OpenAIUsage{
				InputTokens:          2,
				OutputTokens:         1,
				CacheReadInputTokens: 5,
			},
			Model:    "gpt-5.1",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 1006},
		User:    &domain.User{ID: 2006},
		Account: &domain.Account{ID: 3006},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, 0, usageRepo.LastLog.InputTokens)
}

func TestOpenAIGatewayServiceRecordUsage_GPT56SeparatesCacheWriteForBillingAndStats(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	svc.billingService = nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(svc.cfg, appbilling.NewPricingServiceWithSnapshot(nil, map[string]*appbilling.LiteLLMModelPricing{
		"gpt-5.6-sol": {
			InputCostPerToken:       5e-6,
			OutputCostPerToken:      30e-6,
			CacheReadInputTokenCost: 0.5e-6,
		},
	})))

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_gpt56_cache_write",
			Usage: domain.OpenAIUsage{
				InputTokens:              1000,
				OutputTokens:             50,
				CacheCreationInputTokens: 200,
				CacheReadInputTokens:     100,
			},
			Model:    "gpt-5.6-sol",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 1056},
		User:    &domain.User{ID: 2056},
		Account: &domain.Account{ID: 3056},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, 700, usageRepo.LastLog.InputTokens)
	require.Equal(t, 200, usageRepo.LastLog.CacheCreationTokens)
	require.Equal(t, 100, usageRepo.LastLog.CacheReadTokens)
	require.Equal(t, 1050, usageRepo.LastLog.TotalTokens())
	require.InDelta(t, 700*5e-6, usageRepo.LastLog.InputCost, 1e-12)
	require.InDelta(t, 200*6.25e-6, usageRepo.LastLog.CacheCreationCost, 1e-12)
	require.InDelta(t, 100*0.5e-6, usageRepo.LastLog.CacheReadCost, 1e-12)
	require.InDelta(t, 50*30e-6, usageRepo.LastLog.OutputCost, 1e-12)
	require.InDelta(t, usageRepo.LastLog.TotalCost*1.1, usageRepo.LastLog.ActualCost, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_Gpt54LongContextBillingDisabledByDefault(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_gpt54_long_context",
			Usage: domain.OpenAIUsage{
				InputTokens:  300000,
				OutputTokens: 2000,
			},
			Model:    "gpt-5.4-2026-03-05",
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 1014},
		User:    &domain.User{ID: 2014},
		Account: &domain.Account{ID: 3014, Platform: domain.PlatformOpenAI},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)

	expectedInput := 300000 * 2.5e-6
	expectedOutput := 2000 * 15e-6
	require.InDelta(t, expectedInput, usageRepo.LastLog.InputCost, 1e-10)
	require.InDelta(t, expectedOutput, usageRepo.LastLog.OutputCost, 1e-10)
	require.InDelta(t, expectedInput+expectedOutput, usageRepo.LastLog.TotalCost, 1e-10)
	require.InDelta(t, (expectedInput+expectedOutput)*1.1, usageRepo.LastLog.ActualCost, 1e-10)
	require.False(t, usageRepo.LastLog.LongContextBillingApplied)
	require.Equal(t, 1, userRepo.deductCalls)
}

func TestOpenAIGatewayServiceRecordUsage_Gpt54LongContextBillingEnabledPerAccount(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_gpt54_long_context_disabled",
			Usage: domain.OpenAIUsage{
				InputTokens:  300000,
				OutputTokens: 2000,
			},
			Model:    "gpt-5.4-2026-03-05",
			Duration: time.Second,
		},
		APIKey: &domain.APIKey{ID: 1015},
		User:   &domain.User{ID: 2015},
		Account: &domain.Account{
			ID:       3015,
			Platform: domain.PlatformOpenAI,
			Extra:    map[string]any{"openai_long_context_billing_enabled": true},
		},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)

	expectedInput := 300000 * 2.5e-6 * 2.0
	expectedOutput := 2000 * 15e-6 * 1.5
	require.InDelta(t, expectedInput, usageRepo.LastLog.InputCost, 1e-10)
	require.InDelta(t, expectedOutput, usageRepo.LastLog.OutputCost, 1e-10)
	require.InDelta(t, expectedInput+expectedOutput, usageRepo.LastLog.TotalCost, 1e-10)
	require.InDelta(t, (expectedInput+expectedOutput)*1.1, usageRepo.LastLog.ActualCost, 1e-10)
	require.True(t, usageRepo.LastLog.LongContextBillingApplied)
}

func TestOpenAIGatewayServiceRecordUsage_SparkShadowUsesCurrentParentBillingSetting(t *testing.T) {
	tests := []struct {
		name          string
		parentEnabled bool
	}{
		{name: "parent opt out overrides stale enabled shadow", parentEnabled: false},
		{name: "parent opt in overrides stale disabled shadow", parentEnabled: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
			accountRepo := &openAIRecordUsageAccountRepoStub{account: &domain.Account{
				ID:       4016,
				Platform: domain.PlatformOpenAI,
				Type:     domain.AccountTypeOAuth,
				Extra:    map[string]any{domain.OpenAILongContextBillingEnabledKey: tt.parentEnabled},
			}}
			svc := newOpenAIRecordUsageServiceForTest(
				usageRepo,
				&openAIRecordUsageUserRepoStub{},
				&openAIRecordUsageSubRepoStub{},
				nil,
			)
			svc.accountRepo = accountRepo
			parentID := int64(4016)

			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result: &domain.OpenAIForwardResult{
					RequestID: "resp_gpt54_shadow_parent_setting",
					Usage:     domain.OpenAIUsage{InputTokens: 300000, OutputTokens: 2000},
					Model:     "gpt-5.4-2026-03-05",
					Duration:  time.Second,
				},
				APIKey: &domain.APIKey{ID: 1016},
				User:   &domain.User{ID: 2016},
				Account: &domain.Account{
					ID:              3016,
					Platform:        domain.PlatformOpenAI,
					Type:            domain.AccountTypeOAuth,
					ParentAccountID: &parentID,
					QuotaDimension:  domain.QuotaDimensionSpark,
					Extra: map[string]any{
						domain.OpenAILongContextBillingEnabledKey: !tt.parentEnabled,
					},
				},
			})

			require.NoError(t, err)
			require.Equal(t, 1, accountRepo.calls)
			require.Equal(t, tt.parentEnabled, usageRepo.LastLog.LongContextBillingApplied)
		})
	}
}

func TestOpenAIGatewayServiceRecordUsage_ServiceTierPriorityUsesFastPricing(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	serviceTier := "priority"
	usage := domain.OpenAIUsage{InputTokens: 100, OutputTokens: 50}

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:   "resp_service_tier_priority",
			ServiceTier: &serviceTier,
			Usage:       usage,
			Model:       "gpt-5.4",
			Duration:    time.Second,
		},
		APIKey:  &domain.APIKey{ID: 1015},
		User:    &domain.User{ID: 2015},
		Account: &domain.Account{ID: 3015},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.NotNil(t, usageRepo.LastLog.ServiceTier)
	require.Equal(t, serviceTier, *usageRepo.LastLog.ServiceTier)

	baseCost, calcErr := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost("gpt-5.4", domain.UsageTokens{InputTokens: 100, OutputTokens: 50}, 1.0)
	require.NoError(t, calcErr)
	require.InDelta(t, baseCost.TotalCost*2, usageRepo.LastLog.TotalCost, 1e-10)
}

func TestOpenAIGatewayServiceRecordUsage_ServiceTierFlexHalvesCost(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	serviceTier := "flex"
	usage := domain.OpenAIUsage{InputTokens: 100, OutputTokens: 50, CacheReadInputTokens: 20}

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:   "resp_service_tier_flex",
			ServiceTier: &serviceTier,
			Usage:       usage,
			Model:       "gpt-5.4",
			Duration:    time.Second,
		},
		APIKey:  &domain.APIKey{ID: 1016},
		User:    &domain.User{ID: 2016},
		Account: &domain.Account{ID: 3016},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)

	baseCost, calcErr := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost("gpt-5.4", domain.UsageTokens{InputTokens: 80, OutputTokens: 50, CacheReadTokens: 20}, 1.0)
	require.NoError(t, calcErr)
	require.InDelta(t, baseCost.TotalCost*0.5, usageRepo.LastLog.TotalCost, 1e-10)
}

func TestNormalizeOpenAIServiceTier(t *testing.T) {
	t.Run("fast maps to priority", func(t *testing.T) {
		got := gatewayprotocol.NormalizeOpenAIServiceTier(" fast ")
		require.NotNil(t, got)
		require.Equal(t, "priority", *got)
	})

	t.Run("openai official tiers preserved", func(t *testing.T) {
		// OpenAI 官方文档定义的合法 tier 值都应被透传保留，避免因白名单过窄
		// 静默剥离客户端显式发送的合法字段。Codex 客户端只发 priority/flex，
		// 所以扩大白名单对 Codex 流量零影响（见 codex-rs/core/src/client.rs）。
		for _, tier := range []string{"priority", "flex", "auto", "default", "scale"} {
			got := gatewayprotocol.NormalizeOpenAIServiceTier(tier)
			require.NotNil(t, got, "tier %q should not be normalized to nil", tier)
			require.Equal(t, tier, *got)
		}
	})

	t.Run("invalid ignored", func(t *testing.T) {
		require.Nil(t, gatewayprotocol.NormalizeOpenAIServiceTier("turbo"))
		require.Nil(t, gatewayprotocol.NormalizeOpenAIServiceTier("xxx"))
	})
}

func TestExtractOpenAIServiceTier(t *testing.T) {
	require.Equal(t, "priority", *extractOpenAIServiceTier(map[string]any{"service_tier": "fast"}))
	require.Equal(t, "flex", *extractOpenAIServiceTier(map[string]any{"service_tier": "flex"}))
	require.Equal(t, "auto", *extractOpenAIServiceTier(map[string]any{"service_tier": "auto"}))
	require.Equal(t, "default", *extractOpenAIServiceTier(map[string]any{"service_tier": "default"}))
	require.Equal(t, "scale", *extractOpenAIServiceTier(map[string]any{"service_tier": "scale"}))
	require.Nil(t, extractOpenAIServiceTier(map[string]any{"service_tier": 1}))
	require.Nil(t, extractOpenAIServiceTier(nil))
}

func TestExtractOpenAIServiceTierFromBody(t *testing.T) {
	require.Equal(t, "priority", *extractOpenAIServiceTierFromBody([]byte(`{"service_tier":"fast"}`)))
	require.Equal(t, "flex", *extractOpenAIServiceTierFromBody([]byte(`{"service_tier":"flex"}`)))
	require.Equal(t, "auto", *extractOpenAIServiceTierFromBody([]byte(`{"service_tier":"auto"}`)))
	require.Equal(t, "default", *extractOpenAIServiceTierFromBody([]byte(`{"service_tier":"default"}`)))
	require.Equal(t, "scale", *extractOpenAIServiceTierFromBody([]byte(`{"service_tier":"scale"}`)))
	require.Nil(t, extractOpenAIServiceTierFromBody([]byte(`{"service_tier":"turbo"}`)))
	require.Nil(t, extractOpenAIServiceTierFromBody(nil))
}

func TestOpenAIGatewayServiceRecordUsage_UsesRequestedModelAndUpstreamModelMetadataFields(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	serviceTier := "priority"
	reasoning := "high"

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:       "resp_billing_model_override",
			BillingModel:    "gpt-5.1-codex",
			Model:           "gpt-5.1",
			UpstreamModel:   "gpt-5.1-codex",
			ServiceTier:     &serviceTier,
			ReasoningEffort: &reasoning,
			Usage: domain.OpenAIUsage{
				InputTokens:  20,
				OutputTokens: 10,
			},
			Duration:     2 * time.Second,
			FirstTokenMs: func() *int { v := 120; return &v }(),
		},
		APIKey:    &domain.APIKey{ID: 10, GroupID: i64p(11), Group: &domain.Group{ID: 11, RateMultiplier: 1.2}},
		User:      &domain.User{ID: 20},
		Account:   &domain.Account{ID: 30},
		UserAgent: "codex-cli/1.0",
		IPAddress: "127.0.0.1",
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "gpt-5.1", usageRepo.LastLog.Model)
	require.Equal(t, "gpt-5.1", usageRepo.LastLog.RequestedModel)
	require.NotNil(t, usageRepo.LastLog.UpstreamModel)
	require.Equal(t, "gpt-5.1-codex", *usageRepo.LastLog.UpstreamModel)
	require.NotNil(t, usageRepo.LastLog.ServiceTier)
	require.Equal(t, serviceTier, *usageRepo.LastLog.ServiceTier)
	require.NotNil(t, usageRepo.LastLog.ReasoningEffort)
	require.Equal(t, reasoning, *usageRepo.LastLog.ReasoningEffort)
	require.NotNil(t, usageRepo.LastLog.UserAgent)
	require.Equal(t, "codex-cli/1.0", *usageRepo.LastLog.UserAgent)
	require.NotNil(t, usageRepo.LastLog.IPAddress)
	require.Equal(t, "127.0.0.1", *usageRepo.LastLog.IPAddress)
	require.NotNil(t, usageRepo.LastLog.GroupID)
	require.Equal(t, int64(11), *usageRepo.LastLog.GroupID)
	require.Equal(t, 1, userRepo.deductCalls)
}

func TestOpenAIGatewayServiceRecordUsage_PreservesChannelMappedUpstreamModel(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "openai_channel_mapping_models",
			Model:         "gpt-5.6-terra",
			UpstreamModel: "gpt-5.6-terra",
			Usage: domain.OpenAIUsage{
				InputTokens:  20,
				OutputTokens: 10,
			},
			Duration: time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10},
		User:    &domain.User{ID: 20},
		Account: &domain.Account{ID: 30},
		ChannelUsageFields: appbilling.ChannelUsageFields{
			OriginalModel:      "gpt-5.6-sol",
			ChannelMappedModel: "gpt-5.6-terra",
		},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "gpt-5.6-sol", usageRepo.LastLog.RequestedModel)
	require.Equal(t, "gpt-5.6-terra", usageRepo.LastLog.Model)
	require.NotNil(t, usageRepo.LastLog.UpstreamModel)
	require.Equal(t, "gpt-5.6-terra", *usageRepo.LastLog.UpstreamModel)
}

func TestOpenAIGatewayServiceRecordUsage_PreservesLoopedChannelAndAccountUpstreamModel(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "openai_looped_mapping_models",
			Model:         "gpt-5.6-terra",
			UpstreamModel: "gpt-5.6-sol",
			Usage:         domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10},
			Duration:      time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10},
		User:    &domain.User{ID: 20},
		Account: &domain.Account{ID: 30},
		ChannelUsageFields: appbilling.ChannelUsageFields{
			OriginalModel:      "gpt-5.6-sol",
			ChannelMappedModel: "gpt-5.6-terra",
		},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "gpt-5.6-sol", usageRepo.LastLog.RequestedModel)
	require.Equal(t, "gpt-5.6-terra", usageRepo.LastLog.Model)
	require.NotNil(t, usageRepo.LastLog.UpstreamModel)
	require.Equal(t, "gpt-5.6-sol", *usageRepo.LastLog.UpstreamModel)
}

func TestOpenAIGatewayServiceRecordUsage_BillsMappedRequestsUsingRequestedModel(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	usage := domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10}

	// Billing should use the requested model ("gpt-5.1"), not the upstream mapped model ("gpt-5.1-codex").
	// This ensures pricing is always based on the model the user requested.
	expectedCost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost("gpt-5.1", domain.UsageTokens{
		InputTokens:  20,
		OutputTokens: 10,
	}, 1.1)
	require.NoError(t, err)

	err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "resp_upstream_model_billing_fallback",
			Model:         "gpt-5.1",
			UpstreamModel: "gpt-5.1-codex",
			Usage:         usage,
			Duration:      time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10},
		User:    &domain.User{ID: 20},
		Account: &domain.Account{ID: 30},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "gpt-5.1", usageRepo.LastLog.Model)
	require.Equal(t, expectedCost.ActualCost, usageRepo.LastLog.ActualCost)
	require.Equal(t, expectedCost.TotalCost, usageRepo.LastLog.TotalCost)
	require.Equal(t, expectedCost.ActualCost, userRepo.lastAmount)
}

func TestOpenAIGatewayServiceRecordUsage_ChannelMappedDoesNotOverrideBillingModelWhenUnmapped(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	usage := domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10}

	// 渠道未发生模型映射时，应使用 result.BillingModel 中记录的实际上游计费模型，
	// 而不是未映射的原始请求模型。
	expectedCost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost("gpt-5.1", domain.UsageTokens{
		InputTokens:  20,
		OutputTokens: 10,
	}, 1.1)
	require.NoError(t, err)

	err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "resp_channel_unmapped_billing",
			Model:         "glm",
			BillingModel:  "gpt-5.1",
			UpstreamModel: "gpt-5.1",
			Usage:         usage,
			Duration:      time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10},
		User:    &domain.User{ID: 20},
		Account: &domain.Account{ID: 30},
		ChannelUsageFields: appbilling.ChannelUsageFields{
			ChannelID:          1,
			OriginalModel:      "glm",
			ChannelMappedModel: "glm", // channel did NOT map
			BillingModelSource: domain.BillingModelSourceChannelMapped,
		},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, expectedCost.ActualCost, usageRepo.LastLog.ActualCost)
	require.True(t, usageRepo.LastLog.ActualCost > 0, "cost must not be zero")
}

func TestOpenAIGatewayServiceRecordUsage_ChannelMappedOverridesBillingModelWhenMapped(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	usage := domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10}

	// When channel DID map the model (ChannelMappedModel != OriginalModel),
	// billing should use the channel-mapped model, honoring admin intent.
	expectedCost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost("gpt-5.1", domain.UsageTokens{
		InputTokens:  20,
		OutputTokens: 10,
	}, 1.1)
	require.NoError(t, err)

	err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "resp_channel_mapped_billing",
			Model:         "glm",
			BillingModel:  "gpt-5.1-codex",
			UpstreamModel: "gpt-5.1-codex",
			Usage:         usage,
			Duration:      time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10},
		User:    &domain.User{ID: 20},
		Account: &domain.Account{ID: 30},
		ChannelUsageFields: appbilling.ChannelUsageFields{
			ChannelID:          1,
			OriginalModel:      "glm",
			ChannelMappedModel: "gpt-5.1", // channel mapped glm → gpt-5.1
			BillingModelSource: domain.BillingModelSourceChannelMapped,
		},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, expectedCost.ActualCost, usageRepo.LastLog.ActualCost)
	require.True(t, usageRepo.LastLog.ActualCost > 0, "cost must not be zero")
}

func TestOpenAIGatewayServiceRecordUsage_ResponsesMappedBillingModelHonorsBillingModelSource(t *testing.T) {
	usage := domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10}
	tokens := domain.UsageTokens{InputTokens: 20, OutputTokens: 10}

	tests := []struct {
		name               string
		billingModelSource string
		wantBillingModel   string
	}{
		{
			name:               "upstream uses mapped billing model",
			billingModelSource: domain.BillingModelSourceUpstream,
			wantBillingModel:   "gpt-5.5",
		},
		{
			name:               "requested overrides mapped billing model",
			billingModelSource: domain.BillingModelSourceRequested,
			wantBillingModel:   "gpt-5.4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
			userRepo := &openAIRecordUsageUserRepoStub{}
			subRepo := &openAIRecordUsageSubRepoStub{}
			svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

			expectedCost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost(tt.wantBillingModel, tokens, 1.1)
			require.NoError(t, err)

			err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result: &domain.OpenAIForwardResult{
					RequestID:     "resp_mapped_billing_model_source",
					Model:         "gpt-5.4",
					BillingModel:  "gpt-5.5",
					UpstreamModel: "gpt-5.5",
					Usage:         usage,
					Duration:      time.Second,
				},
				APIKey:  &domain.APIKey{ID: 10},
				User:    &domain.User{ID: 20},
				Account: &domain.Account{ID: 30},
				ChannelUsageFields: appbilling.ChannelUsageFields{
					OriginalModel:      "gpt-5.4",
					ChannelMappedModel: "gpt-5.4",
					BillingModelSource: tt.billingModelSource,
				},
			})

			require.NoError(t, err)
			require.NotNil(t, usageRepo.LastLog)
			require.Equal(t, "gpt-5.4", usageRepo.LastLog.Model)
			require.InDelta(t, expectedCost.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
			require.InDelta(t, expectedCost.ActualCost, userRepo.lastAmount, 1e-12)
			require.True(t, usageRepo.LastLog.ActualCost > 0, "cost must not be zero")
		})
	}
}

func TestOpenAIGatewayServiceRecordUsage_BillsCompactOpenAIModelAlias(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	usage := domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10}

	expectedCost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost("gpt-5.5", domain.UsageTokens{
		InputTokens:  20,
		OutputTokens: 10,
	}, 1.1)
	require.NoError(t, err)

	err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "resp_compact_openai_alias",
			Model:         "gpt5.5",
			UpstreamModel: "gpt-5.4",
			Usage:         usage,
			Duration:      time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10},
		User:    &domain.User{ID: 20},
		Account: &domain.Account{ID: 30},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "gpt5.5", usageRepo.LastLog.Model)
	require.NotNil(t, usageRepo.LastLog.UpstreamModel)
	require.Equal(t, "gpt-5.4", *usageRepo.LastLog.UpstreamModel)
	require.InDelta(t, expectedCost.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
	require.True(t, usageRepo.LastLog.ActualCost > 0, "cost must not be zero")
	require.InDelta(t, expectedCost.ActualCost, userRepo.lastAmount, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_FallsBackToUpstreamModelWhenPrimaryUnpriceable(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	usage := domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10}

	expectedCost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost("gpt-5.4", domain.UsageTokens{
		InputTokens:  20,
		OutputTokens: 10,
	}, 1.1)
	require.NoError(t, err)

	err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:     "resp_unpriceable_primary_upstream_fallback",
			Model:         "not-priceable-alias",
			BillingModel:  "not-priceable-alias",
			UpstreamModel: "gpt-5.4",
			Usage:         usage,
			Duration:      time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10},
		User:    &domain.User{ID: 20},
		Account: &domain.Account{ID: 30},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.InDelta(t, expectedCost.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
	require.True(t, usageRepo.LastLog.ActualCost > 0, "cost must not be zero")
	require.InDelta(t, expectedCost.ActualCost, userRepo.lastAmount, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_UnpricedTokenModelFallsBackToZeroCostUsageLog(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_unpriceable_without_upstream",
			Model:     "not-priceable-alias",
			Usage:     domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10},
			Duration:  time.Second,
		},
		APIKey:  &domain.APIKey{ID: 10},
		User:    &domain.User{ID: 20},
		Account: &domain.Account{ID: 30},
	})

	require.NoError(t, err)
	require.Equal(t, 1, usageRepo.Calls)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "not-priceable-alias", usageRepo.LastLog.Model)
	require.Equal(t, 20, usageRepo.LastLog.InputTokens)
	require.Equal(t, 10, usageRepo.LastLog.OutputTokens)
	require.Zero(t, usageRepo.LastLog.TotalCost)
	require.Zero(t, usageRepo.LastLog.ActualCost)
	require.Equal(t, 0, userRepo.deductCalls)
	require.Equal(t, 0, subRepo.incrementCalls)
}

func TestOpenAIGatewayServiceRecordUsage_SubscriptionBillingSetsSubscriptionFields(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	subscription := &domain.UserSubscription{ID: 99}

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_subscription_billing",
			Usage:     domain.OpenAIUsage{InputTokens: 10, OutputTokens: 5},
			Model:     "gpt-5.1",
			Duration:  time.Second,
		},
		APIKey:       &domain.APIKey{ID: 100, GroupID: i64p(88), Group: &domain.Group{ID: 88, SubscriptionType: domain.SubscriptionTypeSubscription, RateMultiplier: 1.0}},
		User:         &domain.User{ID: 200},
		Account:      &domain.Account{ID: 300},
		Subscription: subscription,
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, domain.BillingTypeSubscription, usageRepo.LastLog.BillingType)
	require.NotNil(t, usageRepo.LastLog.SubscriptionID)
	require.Equal(t, subscription.ID, *usageRepo.LastLog.SubscriptionID)
	require.Equal(t, 1, subRepo.incrementCalls)
	require.Equal(t, 0, userRepo.deductCalls)
}

func TestOpenAIGatewayServiceRecordUsage_SimpleModeSkipsBillingAfterPersist(t *testing.T) {
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)
	svc.cfg.RunMode = config.RunModeSimple

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_simple_mode",
			Usage:     domain.OpenAIUsage{InputTokens: 10, OutputTokens: 5},
			Model:     "gpt-5.1",
			Duration:  time.Second,
		},
		APIKey:  &domain.APIKey{ID: 1000},
		User:    &domain.User{ID: 2000},
		Account: &domain.Account{ID: 3000},
	})

	require.NoError(t, err)
	require.Equal(t, 1, usageRepo.Calls)
	require.Equal(t, 0, userRepo.deductCalls)
	require.Equal(t, 0, subRepo.incrementCalls)
}

func TestOpenAIGatewayServiceRecordUsage_ImageOnlyUsageStillPersists(t *testing.T) {
	firstTokenMs := 8000
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:    "resp_image_only_usage",
			Model:        "gpt-image-2",
			ImageCount:   2,
			ImageSize:    "1K",
			Duration:     time.Second,
			FirstTokenMs: &firstTokenMs,
		},
		APIKey:  &domain.APIKey{ID: 1007},
		User:    &domain.User{ID: 2007},
		Account: &domain.Account{ID: 3007},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, 2, usageRepo.LastLog.ImageCount)
	require.Nil(t, usageRepo.LastLog.FirstTokenMs)
	require.NotNil(t, usageRepo.LastLog.ImageSize)
	require.Equal(t, "1K", *usageRepo.LastLog.ImageSize)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeImage), *usageRepo.LastLog.BillingMode)
}

func TestOpenAIGatewayServiceRecordUsage_EmptyImageSizeDefaultsBeforeBillingAndPersistence(t *testing.T) {
	imagePrice2K := 0.31
	groupID := int64(1201)
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:  "resp_image_default_size",
			Model:      "gpt-image-2",
			ImageCount: 2,
			ImageSize:  "",
			Duration:   time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      11201,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				RateMultiplier: 1.0,
				ImagePrice2K:   &imagePrice2K,
			},
		},
		User:    &domain.User{ID: 21201},
		Account: &domain.Account{ID: 31201},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, 2, usageRepo.LastLog.ImageCount)
	require.NotNil(t, usageRepo.LastLog.ImageSize)
	require.Equal(t, domain.ImageBillingSize2K, *usageRepo.LastLog.ImageSize)
	require.NotNil(t, usageRepo.LastLog.ImageSizeSource)
	require.Equal(t, domain.ImageSizeSourceDefault, *usageRepo.LastLog.ImageSizeSource)
	require.Nil(t, usageRepo.LastLog.ImageInputSize)
	require.Nil(t, usageRepo.LastLog.ImageOutputSize)
	require.InDelta(t, 0.62, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.62, usageRepo.LastLog.ActualCost, 1e-12)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeImage), *usageRepo.LastLog.BillingMode)
}

func TestOpenAIGatewayServiceRecordUsage_OutputImageSizeWinsBeforeBillingAndPersistence(t *testing.T) {
	imagePrice1K := 0.11
	imagePrice4K := 0.44
	groupID := int64(1202)
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:        "resp_image_output_size",
			Model:            "gpt-image-2",
			ImageCount:       1,
			ImageInputSize:   "1024x1024",
			ImageOutputSizes: []string{"3840x2160"},
			Duration:         time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      11202,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				RateMultiplier: 1.0,
				ImagePrice1K:   &imagePrice1K,
				ImagePrice4K:   &imagePrice4K,
			},
		},
		User:    &domain.User{ID: 21202},
		Account: &domain.Account{ID: 31202},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.NotNil(t, usageRepo.LastLog.ImageSize)
	require.Equal(t, domain.ImageBillingSize4K, *usageRepo.LastLog.ImageSize)
	require.NotNil(t, usageRepo.LastLog.ImageInputSize)
	require.Equal(t, "1024x1024", *usageRepo.LastLog.ImageInputSize)
	require.NotNil(t, usageRepo.LastLog.ImageOutputSize)
	require.Equal(t, "3840x2160", *usageRepo.LastLog.ImageOutputSize)
	require.NotNil(t, usageRepo.LastLog.ImageSizeSource)
	require.Equal(t, domain.ImageSizeSourceOutput, *usageRepo.LastLog.ImageSizeSource)
	require.Equal(t, map[string]int{domain.ImageBillingSize4K: 1}, usageRepo.LastLog.ImageSizeBreakdown)
	require.InDelta(t, 0.44, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.44, usageRepo.LastLog.ActualCost, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_ImageUsesPerImageBillingEvenWithUsageTokens(t *testing.T) {
	imagePrice := 0.02
	groupID := int64(12)

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	subRepo := &openAIRecordUsageSubRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID: "resp_image_per_request",
			Model:     "gpt-image-2",
			Usage: domain.OpenAIUsage{
				InputTokens:       1110,
				OutputTokens:      1756,
				ImageOutputTokens: 1756,
			},
			ImageCount: 2,
			ImageSize:  "1K",
			Duration:   time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      1008,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				RateMultiplier: 1.0,
				ImagePrice1K:   &imagePrice,
			},
		},
		User:    &domain.User{ID: 2008},
		Account: &domain.Account{ID: 3008},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeImage), *usageRepo.LastLog.BillingMode)
	require.Equal(t, 2, usageRepo.LastLog.ImageCount)
	require.InDelta(t, 0.04, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.04, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, 0.0, usageRepo.LastLog.InputCost, 1e-12)
	require.InDelta(t, 0.0, usageRepo.LastLog.OutputCost, 1e-12)
	require.InDelta(t, 0.0, usageRepo.LastLog.ImageOutputCost, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_ImageSharedMultiplierPreservesExistingBehavior(t *testing.T) {
	imagePrice := 0.2
	groupID := int64(121)

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:  "resp_image_shared_multiplier",
			Model:      "gpt-image-2",
			ImageCount: 1,
			ImageSize:  "1K",
			Duration:   time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10121,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                   groupID,
				RateMultiplier:       0.15,
				ImageRateIndependent: false,
				ImageRateMultiplier:  1,
				ImagePrice1K:         &imagePrice,
			},
		},
		User:    &domain.User{ID: 20121},
		Account: &domain.Account{ID: 30121},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.InDelta(t, 0.2, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.03, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, 0.15, usageRepo.LastLog.RateMultiplier, 1e-12)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeImage), *usageRepo.LastLog.BillingMode)
}

func TestOpenAIGatewayServiceRecordUsage_ImageSharedMultiplierUsesUserGroupOverride(t *testing.T) {
	imagePrice := 0.5
	userRate := 0.2
	groupID := int64(125)

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(
		usageRepo,
		&openAIRecordUsageUserRepoStub{},
		&openAIRecordUsageSubRepoStub{},
		&openAIUserGroupRateRepoStub{rate: &userRate},
	)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:  "resp_image_user_group_override",
			Model:      "gpt-image-2",
			ImageCount: 1,
			ImageSize:  "1K",
			Duration:   time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10125,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                   groupID,
				RateMultiplier:       0.15,
				ImageRateIndependent: false,
				ImageRateMultiplier:  1,
				ImagePrice1K:         &imagePrice,
			},
		},
		User:    &domain.User{ID: 20125},
		Account: &domain.Account{ID: 30125},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.InDelta(t, 0.5, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.1, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, 0.2, usageRepo.LastLog.RateMultiplier, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_ImageIndependentMultiplierUsesImageRate(t *testing.T) {
	imagePrice := 0.2
	groupID := int64(122)

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:  "resp_image_independent_multiplier",
			Model:      "gpt-image-2",
			ImageCount: 1,
			ImageSize:  "1K",
			Duration:   time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10122,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                   groupID,
				RateMultiplier:       0.15,
				ImageRateIndependent: true,
				ImageRateMultiplier:  1,
				ImagePrice1K:         &imagePrice,
			},
		},
		User:    &domain.User{ID: 20122},
		Account: &domain.Account{ID: 30122},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.InDelta(t, 0.2, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.2, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, 1.0, usageRepo.LastLog.RateMultiplier, 1e-12)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeImage), *usageRepo.LastLog.BillingMode)
}

func TestGrokVideoBillingUsesSeparateVideoRateMultiplier(t *testing.T) {
	imagePrice2K := 0.4
	videoPrice480P := 0.08
	groupID := int64(126)

	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:            "video-request-123",
			ResponseID:           "video-request-123",
			Model:                "grok-imagine-video-1.5",
			BillingModel:         "grok-imagine-video-1.5",
			ImageCount:           1,
			VideoCount:           1,
			VideoResolution:      domain.VideoBillingResolution480P,
			VideoDurationSeconds: 1,
			Duration:             time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10126,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                   groupID,
				Platform:             domain.PlatformGrok,
				RateMultiplier:       0.15,
				ImageRateIndependent: true,
				ImageRateMultiplier:  0.5,
				ImagePrice2K:         &imagePrice2K,
				VideoRateIndependent: true,
				VideoRateMultiplier:  0.25,
				VideoPrice480P:       &videoPrice480P,
			},
		},
		User:    &domain.User{ID: 20126},
		Account: &domain.Account{ID: 30126, Platform: domain.PlatformGrok},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, "grok-imagine-video-1.5", usageRepo.LastLog.Model)
	require.Equal(t, 1, usageRepo.LastLog.ImageCount)
	require.Nil(t, usageRepo.LastLog.ImageSize)
	require.InDelta(t, 0.08, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.02, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, 0.25, usageRepo.LastLog.RateMultiplier, 1e-12)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeVideo), *usageRepo.LastLog.BillingMode)
	require.Equal(t, 1, usageRepo.LastLog.VideoCount)
	require.NotNil(t, usageRepo.LastLog.VideoResolution)
	require.Equal(t, domain.VideoBillingResolution480P, *usageRepo.LastLog.VideoResolution)
	require.NotNil(t, usageRepo.LastLog.VideoDurationSeconds)
	require.Equal(t, 1, *usageRepo.LastLog.VideoDurationSeconds)
}

func TestOpenAIGatewayServiceRecordUsage_GrokVideoUsesDefaultRateCard(t *testing.T) {
	groupID := int64(1261)
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:       "video-default-rate-card",
			ResponseID:      "video-default-rate-card",
			Model:           "grok-imagine-video-1.5",
			BillingModel:    "grok-imagine-video-1.5",
			ImageCount:      1,
			VideoCount:      1,
			VideoResolution: domain.VideoBillingResolution720P,
			Duration:        time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      101261,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				Platform:       domain.PlatformGrok,
				RateMultiplier: 1,
			},
		},
		User:    &domain.User{ID: 201261},
		Account: &domain.Account{ID: 301261, Platform: domain.PlatformGrok},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Nil(t, usageRepo.LastLog.ImageSize)
	// 结果未携带 duration 时按上游默认 8 秒计费：0.14 USD/s × 8s。
	require.InDelta(t, 0.14*8, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.14*8, usageRepo.LastLog.ActualCost, 1e-12)
	require.Equal(t, 1, usageRepo.LastLog.ImageCount)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeVideo), *usageRepo.LastLog.BillingMode)
	require.Equal(t, 1, usageRepo.LastLog.VideoCount)
	require.NotNil(t, usageRepo.LastLog.VideoDurationSeconds)
	require.Equal(t, domain.VideoBillingDefaultDurationSeconds, *usageRepo.LastLog.VideoDurationSeconds)
}

func TestOpenAIGatewayServiceRecordUsage_GroupImagePriceOverridesChannelImagePrice(t *testing.T) {
	groupID := int64(127)
	channelPrice := 0.201
	groupImagePrice2K := 0.021
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](newOpenAIImageChannelPricingResolverForTest(t, groupID, "grok-imagine-image-quality", channelPrice))

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:    "resp_grok_image_group_price",
			Model:        "grok-imagine-image-quality",
			BillingModel: "grok-imagine-image-quality",
			ImageCount:   1,
			ImageSize:    domain.ImageBillingSize2K,
			Duration:     time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10127,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                   groupID,
				Platform:             domain.PlatformGrok,
				RateMultiplier:       1,
				ImageRateIndependent: true,
				ImageRateMultiplier:  1,
				ImagePrice2K:         &groupImagePrice2K,
			},
		},
		User:    &domain.User{ID: 20127},
		Account: &domain.Account{ID: 30127, Platform: domain.PlatformGrok},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, 1, usageRepo.LastLog.ImageCount)
	require.Equal(t, domain.ImageBillingSize2K, *usageRepo.LastLog.ImageSize)
	require.InDelta(t, 0.021, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.021, usageRepo.LastLog.ActualCost, 1e-12)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeImage), *usageRepo.LastLog.BillingMode)
}

func TestOpenAIGatewayServiceRecordUsage_GroupVideoPriceOverridesChannelImagePrice(t *testing.T) {
	groupID := int64(128)
	channelPrice := 0.201
	groupVideoPrice720P := 0.037
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](newOpenAIImageChannelPricingResolverForTest(t, groupID, "grok-imagine-video", channelPrice))

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:            "resp_grok_video_group_price",
			Model:                "grok-imagine-video",
			BillingModel:         "grok-imagine-video",
			ImageCount:           1,
			VideoCount:           1,
			VideoResolution:      domain.VideoBillingResolution720P,
			VideoDurationSeconds: 1,
			Duration:             time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10128,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                   groupID,
				Platform:             domain.PlatformGrok,
				RateMultiplier:       1,
				VideoRateIndependent: true,
				VideoRateMultiplier:  1,
				VideoPrice720P:       &groupVideoPrice720P,
			},
		},
		User:    &domain.User{ID: 20128},
		Account: &domain.Account{ID: 30128, Platform: domain.PlatformGrok},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Equal(t, 1, usageRepo.LastLog.ImageCount)
	require.Nil(t, usageRepo.LastLog.ImageSize)
	require.InDelta(t, 0.037, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.037, usageRepo.LastLog.ActualCost, 1e-12)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeVideo), *usageRepo.LastLog.BillingMode)
}

func TestOpenAIGatewayServiceRecordUsage_HydratesGroupImagePriceWhenAuthSnapshotOmitsIt(t *testing.T) {
	groupID := int64(130)
	groupImagePrice2K := 0.021
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	var channelServiceFixtureGroupRepo83060 ports.GroupRepository = &openAIMediaPriceGroupRepoStub{group: &domain.Group{
		ID:             groupID,
		Platform:       domain.PlatformGrok,
		RateMultiplier: 1,
		ImagePrice2K:   &groupImagePrice2K,
	}}
	var channelService *routing.ChannelService
	channelCache := testutil.NewChannelFixture()
	channelCache.LoadedAt = time.Now()
	channelService = newTestChannelServiceFromFixture(channelCache, channelServiceFixtureGroupRepo83060)
	svc.channelService = nilcontract.Normalize[GatewayChannelReader](channelService)
	refreshed := svc.apiKeyWithFreshGroupMediaPricing(context.Background(), &domain.APIKey{GroupID: i64p(groupID), Group: &domain.Group{ID: groupID}})
	require.NotNil(t, refreshed.Group.ImagePrice2K)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:    "resp_grok_image_hydrated_price",
			Model:        "grok-imagine-image-quality",
			BillingModel: "grok-imagine-image-quality",
			ImageCount:   1,
			ImageSize:    domain.ImageBillingSize2K,
			Duration:     time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10130,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				Platform:       domain.PlatformGrok,
				RateMultiplier: 1,
			},
		},
		User:    &domain.User{ID: 20130},
		Account: &domain.Account{ID: 30130, Platform: domain.PlatformGrok},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.InDelta(t, 0.021, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.021, usageRepo.LastLog.ActualCost, 1e-12)
	require.Equal(t, string(domain.BillingModeImage), *usageRepo.LastLog.BillingMode)
}

func TestOpenAIGatewayServiceRecordUsage_HydratesGroupVideoPriceWhenAuthSnapshotOmitsIt(t *testing.T) {
	groupID := int64(131)
	groupVideoPrice720P := 0.037
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	var channelServiceFixtureGroupRepo84856 ports.GroupRepository = &openAIMediaPriceGroupRepoStub{group: &domain.Group{
		ID:             groupID,
		Platform:       domain.PlatformGrok,
		RateMultiplier: 1,
		VideoPrice720P: &groupVideoPrice720P,
	}}
	var channelService *routing.ChannelService
	channelCache := testutil.NewChannelFixture()
	channelCache.LoadedAt = time.Now()
	channelService = newTestChannelServiceFromFixture(channelCache, channelServiceFixtureGroupRepo84856)
	svc.channelService = nilcontract.Normalize[GatewayChannelReader](channelService)
	refreshed := svc.apiKeyWithFreshGroupMediaPricing(context.Background(), &domain.APIKey{GroupID: i64p(groupID), Group: &domain.Group{ID: groupID}})
	require.NotNil(t, refreshed.Group.VideoPrice720P)

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:            "resp_grok_video_hydrated_price",
			Model:                "grok-imagine-video",
			BillingModel:         "grok-imagine-video",
			ImageCount:           1,
			VideoCount:           1,
			VideoResolution:      domain.VideoBillingResolution720P,
			VideoDurationSeconds: 1,
			Duration:             time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10131,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				Platform:       domain.PlatformGrok,
				RateMultiplier: 1,
			},
		},
		User:    &domain.User{ID: 20131},
		Account: &domain.Account{ID: 30131, Platform: domain.PlatformGrok},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.Nil(t, usageRepo.LastLog.ImageSize)
	require.InDelta(t, 0.037, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.037, usageRepo.LastLog.ActualCost, 1e-12)
	require.Equal(t, string(domain.BillingModeVideo), *usageRepo.LastLog.BillingMode)
}

// 视频请求命中渠道 token 计费时走 token 路径；此时行是 billing_mode='token'、image_count=1、
// image_size=NULL，必须携带 video_count>0 才能通过 usage_logs 的 image_size check 约束
// （迁移 172），否则整个计费事务会因约束违反而丢失。
func TestOpenAIGatewayServiceRecordUsage_GrokVideoWithTokenChannelPricingKeepsVideoMetadata(t *testing.T) {
	groupID := int64(132)
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](newOpenAITokenImageChannelPricingResolverForTest(t, groupID, "grok-imagine-video"))

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:            "resp_grok_video_token_channel",
			Model:                "grok-imagine-video",
			BillingModel:         "grok-imagine-video",
			ImageCount:           1,
			VideoCount:           1,
			VideoResolution:      domain.VideoBillingResolution720P,
			VideoDurationSeconds: 5,
			Usage:                domain.OpenAIUsage{InputTokens: 100, OutputTokens: 200},
			Duration:             time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10132,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:             groupID,
				Platform:       domain.PlatformGrok,
				RateMultiplier: 1,
			},
		},
		User:    &domain.User{ID: 20132},
		Account: &domain.Account{ID: 30132, Platform: domain.PlatformGrok},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeToken), *usageRepo.LastLog.BillingMode)
	require.Nil(t, usageRepo.LastLog.ImageSize)
	require.Equal(t, 1, usageRepo.LastLog.ImageCount)
	require.Equal(t, 1, usageRepo.LastLog.VideoCount)
	require.NotNil(t, usageRepo.LastLog.VideoResolution)
	require.Equal(t, domain.VideoBillingResolution720P, *usageRepo.LastLog.VideoResolution)
	require.NotNil(t, usageRepo.LastLog.VideoDurationSeconds)
	require.Equal(t, 5, *usageRepo.LastLog.VideoDurationSeconds)
}

func TestOpenAIGatewayServiceRecordUsage_ChannelImageBillingUsesImageCountAndSharedMultiplier(t *testing.T) {
	groupID := int64(123)
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](newOpenAIImageChannelPricingResolverForTest(t, groupID, "gpt-image-2", 0.25))

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:  "resp_image_channel_shared",
			Model:      "gpt-image-2",
			ImageCount: 3,
			ImageSize:  "1K",
			Duration:   time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10123,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                   groupID,
				RateMultiplier:       0.15,
				ImageRateIndependent: false,
				ImageRateMultiplier:  1,
			},
		},
		User:    &domain.User{ID: 20123},
		Account: &domain.Account{ID: 30123},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.InDelta(t, 0.75, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.1125, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, 0.15, usageRepo.LastLog.RateMultiplier, 1e-12)
	require.Equal(t, 3, usageRepo.LastLog.ImageCount)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeImage), *usageRepo.LastLog.BillingMode)
}

func TestOpenAIGatewayServiceRecordUsage_ChannelImageBillingUsesImageCountAndIndependentMultiplier(t *testing.T) {
	groupID := int64(124)
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](newOpenAIImageChannelPricingResolverForTest(t, groupID, "gpt-image-2", 0.25))

	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:  "resp_image_channel_independent",
			Model:      "gpt-image-2",
			ImageCount: 3,
			ImageSize:  "1K",
			Duration:   time.Second,
		},
		APIKey: &domain.APIKey{
			ID:      10124,
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:                   groupID,
				RateMultiplier:       0.15,
				ImageRateIndependent: true,
				ImageRateMultiplier:  1,
			},
		},
		User:    &domain.User{ID: 20124},
		Account: &domain.Account{ID: 30124},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.InDelta(t, 0.75, usageRepo.LastLog.TotalCost, 1e-12)
	require.InDelta(t, 0.75, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, 1.0, usageRepo.LastLog.RateMultiplier, 1e-12)
	require.Equal(t, 3, usageRepo.LastLog.ImageCount)
	require.NotNil(t, usageRepo.LastLog.BillingMode)
	require.Equal(t, string(domain.BillingModeImage), *usageRepo.LastLog.BillingMode)
}

func newOpenAIImageChannelPricingResolverForTest(t *testing.T, groupID int64, model string, price float64) *appbilling.ModelPricingResolver {
	t.Helper()
	cache := testutil.NewChannelFixture()
	cache.PricingByGroupModel[testutil.ChannelModelKey{GroupID: groupID, Model: model}] = &domain.ChannelModelPricing{
		BillingMode:     domain.BillingModeImage,
		PerRequestPrice: &price,
	}
	cache.ChannelByGroupID[groupID] = &domain.Channel{ID: groupID, Status: domain.StatusActive}
	cache.GroupPlatform[groupID] = ""
	cache.LoadedAt = time.Now()
	cs := newTestChannelServiceFromFixture(cache)
	return appbilling.NewModelPricingResolver(cs, appbilling.NewBillingService(&config.Config{}, nil))
}

// 视频必须按秒计费：渠道把模型配成按次（per_request/image）时，不能拿按次价给视频收费，
// 否则 4 秒和 8 秒会收同样的钱。分组没有视频每秒价时应直接报错，而不是按次收 0.3。
func TestOpenAIGatewayServiceCalculateVideoCost_IgnoresChannelPerRequestPricing(t *testing.T) {
	groupID := int64(127)
	svc := newOpenAIRecordUsageServiceForTest(
		&testutil.OpenAIRecordUsageLogRepoStub{},
		&openAIRecordUsageUserRepoStub{},
		&openAIRecordUsageSubRepoStub{},
		nil,
	)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](newOpenAIImageChannelPricingResolverForTest(t, groupID, "seedance", 0.3))

	cost, err := svc.CalculateOpenAIVideoCost(
		context.Background(),
		"seedance",
		&domain.APIKey{GroupID: i64p(groupID), Group: &domain.Group{ID: groupID, RateMultiplier: 1}},
		&domain.OpenAIForwardResult{
			VideoCount:           1,
			VideoResolution:      domain.VideoBillingResolution480P,
			VideoDurationSeconds: 4,
		},
		1,
	)

	require.Nil(t, cost)
	require.Error(t, err)
	require.Contains(t, err.Error(), "video price is not configured")
}

// multimodal 是逐模型定价分组：即使模型名命中 Grok 前缀也不能继承 Grok 默认每秒价，
// 分组级视频价也不参与计费，必须在提交上游前直接报错（由 handler 映射为 503
// video_price_not_configured）。
func TestOpenAIGatewayServiceCalculateVideoCost_MultimodalRejectsUnpricedModel(t *testing.T) {
	groupID := int64(128)
	svc := newOpenAIRecordUsageServiceForTest(
		&testutil.OpenAIRecordUsageLogRepoStub{},
		&openAIRecordUsageUserRepoStub{},
		&openAIRecordUsageSubRepoStub{},
		nil,
	)
	apiKey := &domain.APIKey{
		GroupID: i64p(groupID),
		Group:   &domain.Group{ID: groupID, Platform: domain.PlatformMultimodal, RateMultiplier: 1},
	}

	videoResult := &domain.OpenAIForwardResult{
		VideoCount:           1,
		VideoResolution:      domain.VideoBillingResolution480P,
		VideoDurationSeconds: 4,
	}

	cost, err := svc.CalculateOpenAIVideoCost(
		context.Background(), "grok-imagine-video", apiKey, videoResult, 1,
	)
	require.Nil(t, cost)
	require.Error(t, err)
	require.Contains(t, err.Error(), "video price is not configured")

	// 只配置分组级视频价、没有任何逐模型条目时仍然无价：分组级价对 multimodal 不生效。
	price := 0.075
	apiKey.Group.VideoPrice480P = &price
	cost, err = svc.CalculateOpenAIVideoCost(
		context.Background(), "grok-imagine-video", apiKey, videoResult, 1,
	)
	require.Nil(t, cost)
	require.Error(t, err)
	require.Contains(t, err.Error(), "video price is not configured")
}

// multimodal 分组的逐模型视频条目必须按分辨率命中每秒价：只配了 480p 时，720p 请求
// 既不能算出 0 元放行，也不能退回到 480p 层级或上下文 0 档，更不能借用分组级视频价，
// 而应直接报错（handler 映射为 503 video_price_not_configured）。
func TestOpenAIGatewayServiceCalculateVideoCost_MultimodalModelVideoTierMustMatchResolution(t *testing.T) {
	groupID := int64(129)
	price480 := 0.05
	price720 := 0.16
	group := &domain.Group{
		ID:       groupID,
		Platform: domain.PlatformMultimodal,
		ModelPricing: []domain.ChannelModelPricing{{
			Models:      []string{"seedance"},
			BillingMode: domain.BillingModeVideo,
			Intervals: []domain.PricingInterval{
				{TierLabel: domain.VideoBillingResolution480P, PerRequestPrice: &price480},
			},
		}},
	}
	group.CompileModelPricingIndex()
	apiKey := &domain.APIKey{GroupID: i64p(groupID), Group: group}

	svc := newOpenAIRecordUsageServiceForTest(
		&testutil.OpenAIRecordUsageLogRepoStub{},
		&openAIRecordUsageUserRepoStub{},
		&openAIRecordUsageSubRepoStub{},
		nil,
	)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](appbilling.NewModelPricingResolver(nil, appbilling.NewBillingService(&config.Config{}, nil)))

	videoResult := func(resolution string) *domain.OpenAIForwardResult {
		return &domain.OpenAIForwardResult{
			VideoCount:           1,
			VideoResolution:      resolution,
			VideoDurationSeconds: 4,
		}
	}

	cost, err := svc.CalculateOpenAIVideoCost(
		context.Background(), "seedance", apiKey, videoResult(domain.VideoBillingResolution720P), 1,
	)
	require.Nil(t, cost)
	require.Error(t, err)
	require.Contains(t, err.Error(), "video price is not configured")

	// 补上 720p 层级后必须按 720p 每秒价计费（0.16 × 4 秒），不能被 480p 层级顶替。
	group.ModelPricing[0].Intervals = append(group.ModelPricing[0].Intervals,
		domain.PricingInterval{TierLabel: domain.VideoBillingResolution720P, PerRequestPrice: &price720})
	group.CompileModelPricingIndex()

	cost, err = svc.CalculateOpenAIVideoCost(
		context.Background(), "seedance", apiKey, videoResult(domain.VideoBillingResolution720P), 1,
	)
	require.NoError(t, err)
	require.NotNil(t, cost)
	require.InDelta(t, 0.64, cost.TotalCost, 1e-10)
	require.InDelta(t, 0.64, cost.ActualCost, 1e-10)
}

type openAIMediaPriceGroupRepoStub struct {
	ports.GroupRepository
	group *domain.Group
	err   error
}

func (s *openAIMediaPriceGroupRepoStub) GetByIDLite(context.Context, int64) (*domain.Group, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.group, nil
}

func TestGatewayServiceCalculateRecordUsageCost_ChannelImageBillingUsesImageCount(t *testing.T) {
	groupID := int64(126)
	billingService := appbilling.NewBillingService(&config.Config{}, nil)
	svc := &GatewayService{
		billingService: nilcontract.Normalize[GatewayBillingEngine](billingService),
		resolver:       nilcontract.Normalize[GatewayModelPricingResolver](newOpenAIImageChannelPricingResolverForTest(t, groupID, "gemini-image", 0.25)),
	}

	cost := svc.calculateRecordUsageCost(
		context.Background(),
		&domain.ForwardResult{Model: "gemini-image", ImageCount: 2, ImageSize: "1K"},
		&domain.APIKey{GroupID: i64p(groupID), Group: &domain.Group{ID: groupID}},
		"gemini-image",
		0.15,
		1.0,
		nil,
	)

	require.NotNil(t, cost)
	require.Equal(t, string(domain.BillingModeImage), cost.BillingMode)
	require.InDelta(t, 0.5, cost.TotalCost, 1e-12)
	require.InDelta(t, 0.5, cost.ActualCost, 1e-12)
}

func TestGatewayServiceCalculateRecordUsageCost_ChannelImageBillingUsesSizeTier(t *testing.T) {
	groupID := int64(127)
	defaultPrice := 0.10
	price4K := 0.40
	cache := testutil.NewChannelFixture()
	cache.PricingByGroupModel[testutil.ChannelModelKey{GroupID: groupID, Model: "gemini-image"}] = &domain.ChannelModelPricing{
		BillingMode:     domain.BillingModeImage,
		PerRequestPrice: &defaultPrice,
		Intervals: []domain.PricingInterval{{
			TierLabel:       "4K",
			PerRequestPrice: &price4K,
		}},
	}
	cache.ChannelByGroupID[groupID] = &domain.Channel{ID: groupID, Status: domain.StatusActive}
	cache.LoadedAt = time.Now()
	channelService := newTestChannelServiceFromFixture(cache)

	svc := &GatewayService{
		billingService: nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(&config.Config{}, nil)),
		resolver:       nilcontract.Normalize[GatewayModelPricingResolver](appbilling.NewModelPricingResolver(channelService, appbilling.NewBillingService(&config.Config{}, nil))),
	}

	cost := svc.calculateRecordUsageCost(
		context.Background(),
		&domain.ForwardResult{Model: "gemini-image", ImageCount: 2, ImageSize: "4K"},
		&domain.APIKey{GroupID: i64p(groupID), Group: &domain.Group{ID: groupID}},
		"gemini-image",
		1.0,
		1.0,
		nil,
	)

	require.NotNil(t, cost)
	require.Equal(t, string(domain.BillingModeImage), cost.BillingMode)
	require.InDelta(t, 0.80, cost.TotalCost, 1e-12)
	require.InDelta(t, 0.80, cost.ActualCost, 1e-12)
}

func TestGatewayServiceCalculateRecordUsageCost_GroupImagePriceOverridesChannelImagePrice(t *testing.T) {
	groupID := int64(129)
	channelPrice := 0.25
	groupImagePrice2K := 0.021

	svc := &GatewayService{
		billingService: nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(&config.Config{}, nil)),
		resolver:       nilcontract.Normalize[GatewayModelPricingResolver](newOpenAIImageChannelPricingResolverForTest(t, groupID, "gemini-image", channelPrice)),
	}

	cost := svc.calculateRecordUsageCost(
		context.Background(),
		&domain.ForwardResult{Model: "gemini-image", ImageCount: 2, ImageSize: domain.ImageBillingSize2K},
		&domain.APIKey{
			GroupID: i64p(groupID),
			Group: &domain.Group{
				ID:           groupID,
				ImagePrice2K: &groupImagePrice2K,
			},
		},
		"gemini-image",
		1.0,
		1.0,
		nil,
	)

	require.NotNil(t, cost)
	require.Equal(t, string(domain.BillingModeImage), cost.BillingMode)
	require.InDelta(t, 0.042, cost.TotalCost, 1e-12)
	require.InDelta(t, 0.042, cost.ActualCost, 1e-12)
}

func TestRecordUsageMarksCyberRequestType(t *testing.T) {
	logStub := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userStub := &openAIRecordUsageUserRepoStub{}
	subStub := &openAIRecordUsageSubRepoStub{}
	rateStub := &openAIUserGroupRateRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(logStub, userStub, subStub, rateStub)

	in := &OpenAIRecordUsageInput{
		CyberBlocked: true,
		Result: &domain.OpenAIForwardResult{
			Model:    "gpt-5",
			Duration: time.Second,
			Usage:    domain.OpenAIUsage{InputTokens: 100, OutputTokens: 0},
		},
		APIKey:  &domain.APIKey{ID: 2, Group: &domain.Group{RateMultiplier: 1}},
		User:    &domain.User{ID: 1},
		Account: &domain.Account{ID: 3},
	}
	require.NoError(t, svc.RecordUsage(context.Background(), in))
	require.NotNil(t, logStub.LastLog)
	require.Equal(t, domain.RequestTypeCyberBlocked, logStub.LastLog.RequestType)
	require.Equal(t, 100, logStub.LastLog.InputTokens, "计费 token 不变(正常计费)")
}

func TestGatewayServiceCalculateRecordUsageCost_ChannelImageBillingNormalizesMissingSizeTier(t *testing.T) {
	groupID := int64(128)
	defaultPrice := 0.10
	price2K := 0.22
	cache := testutil.NewChannelFixture()
	cache.PricingByGroupModel[testutil.ChannelModelKey{GroupID: groupID, Model: "gemini-image"}] = &domain.ChannelModelPricing{
		BillingMode:     domain.BillingModeImage,
		PerRequestPrice: &defaultPrice,
		Intervals: []domain.PricingInterval{{
			TierLabel:       "2K",
			PerRequestPrice: &price2K,
		}},
	}
	cache.ChannelByGroupID[groupID] = &domain.Channel{ID: groupID, Status: domain.StatusActive}
	cache.LoadedAt = time.Now()
	channelService := newTestChannelServiceFromFixture(cache)

	svc := &GatewayService{
		billingService: nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(&config.Config{}, nil)),
		resolver:       nilcontract.Normalize[GatewayModelPricingResolver](appbilling.NewModelPricingResolver(channelService, appbilling.NewBillingService(&config.Config{}, nil))),
	}

	cost := svc.calculateRecordUsageCost(
		context.Background(),
		&domain.ForwardResult{Model: "gemini-image", ImageCount: 2, ImageSize: ""},
		&domain.APIKey{GroupID: i64p(groupID), Group: &domain.Group{ID: groupID}},
		"gemini-image",
		1.0,
		1.0,
		nil,
	)

	require.NotNil(t, cost)
	require.Equal(t, string(domain.BillingModeImage), cost.BillingMode)
	require.InDelta(t, 0.44, cost.TotalCost, 1e-12)
	require.InDelta(t, 0.44, cost.ActualCost, 1e-12)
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

func newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo ports.UsageLogRepository, billingRepo ports.UsageBillingRepository, userRepo ports.UserRepository, subRepo ports.UserSubscriptionRepository, rateRepo ports.UserGroupRateRepository) *OpenAIGatewayService {
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, subRepo, rateRepo)
	svc.usageBillingRepo = billingRepo
	return svc
}

func newOpenAIRecordUsageServiceForTest(usageRepo ports.UsageLogRepository, userRepo ports.UserRepository, subRepo ports.UserSubscriptionRepository, rateRepo ports.UserGroupRateRepository) *OpenAIGatewayService {
	cfg := &config.Config{}
	cfg.Default.RateMultiplier = 1.1
	svc := NewOpenAIGatewayService(
		nil,
		usageRepo,
		nil,
		userRepo,
		subRepo,
		rateRepo,
		nil,
		cfg,
		nil,
		nil,
		appbilling.NewBillingService(cfg, nil),
		nil,
		&appbilling.BillingCacheService{},
		nil,
		&background.DeferredService{},
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil, // userPlatformQuotaRepo
	)
	svc.userGroupRateResolver = nilcontract.Normalize[GatewayUserGroupRateResolver](appbilling.NewUserGroupRateResolver(
		rateRepo,
		nil,
		ResolveUserGroupRateCacheTTL(cfg),
		nil,
		"service.openai_gateway.test",
	))
	return svc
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
	cs := newTestChannelServiceFromFixture(cache)
	return appbilling.NewModelPricingResolver(cs, appbilling.NewBillingService(&config.Config{}, nil))
}

func expectedOpenAICost(t *testing.T, svc *OpenAIGatewayService, model string, usage domain.OpenAIUsage, multiplier float64) *appbilling.CostBreakdown {
	t.Helper()

	cost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost(model, domain.UsageTokens{
		InputTokens:         max(usage.InputTokens-usage.CacheReadInputTokens-usage.CacheCreationInputTokens, 0),
		OutputTokens:        usage.OutputTokens,
		CacheCreationTokens: usage.CacheCreationInputTokens,
		CacheReadTokens:     usage.CacheReadInputTokens,
	}, multiplier)
	require.NoError(t, err)
	return cost
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func TestRecordUsageDefaultsDoNotLeakBetweenRequests(t *testing.T) {
	for _, stream := range []bool{false, true} {
		logs := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		commands := &openAIRecordUsageBillingRepoStub{result: &domain.UsageBillingApplyResult{Applied: true}}
		rates := &openAIUserGroupRateRepoStub{}
		svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, commands, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, rates)
		id := int64(11)
		for n, rate := range []float64{1, 2, 1} {
			key := &domain.APIKey{ID: 1001, UserID: 2001, GroupID: &id, Group: &domain.Group{ID: id, RateMultiplier: rate}}
			err := svc.RecordUsage(t.Context(), &OpenAIRecordUsageInput{
				Result: &domain.OpenAIForwardResult{RequestID: []string{"first", "next", "last"}[n], Stream: stream, Model: "gpt-5.1", Usage: domain.OpenAIUsage{InputTokens: 2000, OutputTokens: 500}},
				APIKey: key, User: &domain.User{ID: key.UserID}, Account: &domain.Account{ID: 3001},
			})
			require.NoError(t, err)
			require.Equal(t, rate, logs.LastLog.RateMultiplier)
			require.InDelta(t, rate*logs.LastLog.TotalCost, commands.lastCmd.BalanceCost, 1e-12)
			require.Positive(t, commands.lastCmd.BalanceCost)
		}
		require.Equal(t, 1, rates.calls)
	}
}

func TestHTTPPassthroughRecordsSentModelWithoutInventingMapping(t *testing.T) {
	const sent = "gpt-6.3-astra"
	for _, public := range []string{sent, "gpt-6.2-astra"} {
		usage := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		svc := newOpenAIRecordUsageServiceForTest(usage, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
		err := svc.RecordUsage(t.Context(), &OpenAIRecordUsageInput{
			Result: &domain.OpenAIForwardResult{RequestID: "passthrough-" + public, Model: sent, UpstreamModel: sent, HTTPPassthrough: true, UpstreamResponseModel: sent, Usage: domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10}},
			APIKey: &domain.APIKey{ID: 10}, User: &domain.User{ID: 20}, Account: &domain.Account{ID: 30},
			ChannelUsageFields: (appbilling.ChannelMappingResult{}).ToUsageFields(public, sent),
		})
		require.NoError(t, err)
		row := usage.LastLog
		require.NotNil(t, row)
		require.Equal(t, public, row.RequestedModel)
		require.Equal(t, sent, row.Model)
		require.Equal(t, sent, *row.UpstreamModel)
		require.Equal(t, sent, *row.UpstreamResponseModel)
		require.False(t, *row.UpstreamModelMismatch)
		if public == sent {
			require.Nil(t, row.ModelMappingChain)
		} else {
			require.Equal(t, public+"→"+sent, *row.ModelMappingChain)
		}
	}
}
