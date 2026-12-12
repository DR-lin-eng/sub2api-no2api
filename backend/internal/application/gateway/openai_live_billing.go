package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/shopspring/decimal"
	"github.com/tidwall/gjson"
)

const CodexVoiceModel = "gpt-live-1-codex"

// IsCodexVoiceSession matches the V3 model used by the stable Codex CLI. Other
// Live sessions retain the existing ChatGPT Desktop DeviceCheck requirement.
func IsCodexVoiceSession(session json.RawMessage) bool {
	return gjson.GetBytes(session, "model").String() == CodexVoiceModel
}

func (s *OpenAIGatewayService) LiveBillingSnapshotForAPIKey(ctx context.Context, key *domain.APIKey) *LiveBillingSnapshot {
	rate := 1.0
	if key.Group != nil && key.GroupID != nil {
		rate = appbilling.RateForKey(ctx, key, key.UserID, *key.GroupID, key.Group.RateMultiplier, s.ResolveUserGroupRateMultiplier)
	}
	quota := s.billingCacheService != nil && s.billingCacheService.HasUserPlatformQuotaLimit(ctx, key.UserID, domain.PlatformOpenAI)
	return &LiveBillingSnapshot{
		RateMultiplier: rate, APIKeyQuota: key.Quota > 0,
		APIKeyRateLimit: key.HasRateLimits(), APIKeyAuthCacheKey: appbilling.HashAPIKeyAuthCacheKey(key.Key),
		UserPlatformQuota: quota,
	}
}

func liveMinuteCost(durationMs int64, multiplier float64) *appbilling.CostBreakdown {
	if durationMs < 0 {
		durationMs = 0
	}
	if multiplier < 0 || math.IsNaN(multiplier) || math.IsInf(multiplier, 0) {
		multiplier = 0
	}
	base := decimal.NewFromInt(durationMs).Mul(decimal.RequireFromString("0.05")).Div(decimal.NewFromInt(60000))
	total, _ := base.Round(domain.UsageBillingMonetaryScale).Float64()
	actual, _ := base.Mul(decimal.NewFromFloat(multiplier)).Round(domain.UsageBillingMonetaryScale).Float64()
	return &appbilling.CostBreakdown{TotalCost: total, ActualCost: actual, BillingMode: string(domain.BillingModeLive)}
}

func (s *OpenAIGatewayService) finalizeBillableLiveCall(record *LiveCallRecord) {
	store, ok := s.cache.(LiveCallBillingStore)
	if !ok {
		return
	}
	ctx, cancel := appbilling.DetachedBillingContext(context.Background())
	defer cancel()
	frozen, err := store.PrepareLiveCallSettlement(ctx, record.CallHash, time.Now())
	if errors.Is(err, appscheduler.ErrLiveCallNotFound) {
		return
	}
	// The lease is no longer needed, even while a durable invoice waits for retry.
	s.releaseLiveLease(record.AccountID, record.UserID, record.APIKeyID, record.LeaseID)
	if err == nil {
		err = s.settleLiveCall(ctx, frozen)
	}
	if err != nil {
		logger.LegacyPrintf("service.openai_live", "Live settlement pending: call_hash=%s err=%v", record.CallHash, err)
	}
}

func (s *OpenAIGatewayService) settleLiveCall(ctx context.Context, record *LiveCallRecord) error {
	store, ok := s.cache.(LiveCallBillingStore)
	if !ok {
		return appscheduler.ErrLiveUnavailable
	}
	if record == nil || record.Billing == nil || s.usageBillingRepo == nil || s.usageLogRepo == nil {
		return appscheduler.ErrLiveUnavailable
	}
	snapshot := record.Billing
	cost := liveMinuteCost(record.BillingDurationMs, snapshot.RateMultiplier)
	billingType := int8(domain.BillingTypeBalance)
	if record.SubscriptionID > 0 {
		billingType = domain.BillingTypeSubscription
	}
	duration := int(record.BillingDurationMs)
	mode := string(domain.BillingModeLive)
	usage := &domain.UsageLog{
		UserID: record.UserID, APIKeyID: record.APIKeyID, AccountID: record.AccountID,
		RequestID: record.CallHash, Model: record.Model, RequestedModel: record.Model,
		GroupID: liveOptionalID(record.GroupID), SubscriptionID: liveOptionalID(record.SubscriptionID),
		TotalCost: cost.TotalCost, ActualCost: cost.ActualCost, RateMultiplier: snapshot.RateMultiplier,
		AccountRateMultiplier: &snapshot.AccountRateMultiplier, BillingType: billingType,
		RequestType: domain.RequestTypeLive, BillingMode: &mode, DurationMs: &duration,
		UserAgent: appbilling.OptionalTrimmedStringPtr(record.UserAgent), IPAddress: appbilling.OptionalTrimmedStringPtr(record.IPAddress),
		InboundEndpoint:  appbilling.OptionalTrimmedStringPtr(record.InboundEndpoint),
		UpstreamEndpoint: appbilling.OptionalTrimmedStringPtr("/backend-api/codex/realtime/calls"), CreatedAt: record.CreatedAt,
	}
	key := &domain.APIKey{ID: record.APIKeyID, UserID: record.UserID, GroupID: usage.GroupID}
	if snapshot.APIKeyRateLimit {
		key.RateLimit5h = 1
	}
	p := &appbilling.PostUsageBillingParams{
		Cost: cost, User: &domain.User{ID: record.UserID}, APIKey: key,
		Account:            &domain.Account{ID: record.AccountID, Type: domain.AccountTypeOAuth, Platform: domain.PlatformOpenAI},
		IsSubscriptionBill: record.SubscriptionID > 0, AccountRateMultiplier: snapshot.AccountRateMultiplier,
		Platform: domain.PlatformOpenAI, DurablePlatformQuota: snapshot.UserPlatformQuota,
	}
	if record.SubscriptionID > 0 {
		p.Subscription = &domain.UserSubscription{ID: record.SubscriptionID}
	}
	cmd := BuildUsageBillingCommand(record.CallHash, usage, p)
	cmd.APIKeyAuthCacheKey = snapshot.APIKeyAuthCacheKey
	if snapshot.APIKeyQuota {
		cmd.APIKeyQuotaCost = cost.ActualCost
	}
	if snapshot.APIKeyRateLimit {
		cmd.APIKeyRateLimitCost = cost.ActualCost
	}
	if snapshot.UserPlatformQuota && record.SubscriptionID == 0 {
		cmd.QuotaPlatform = domain.PlatformOpenAI
		cmd.UserPlatformQuotaCost = cost.ActualCost
	}
	cmd.Normalize()
	result, err := s.usageBillingRepo.Apply(ctx, cmd)
	if err != nil {
		return err
	}
	if result == nil {
		return errors.New("live billing returned no result")
	}
	if result.Applied {
		finalizePostUsageBilling(ctx, p, s.billingDeps(), result)
	}
	// Keep the Redis invoice discoverable until the usage row is also durable.
	if _, err := s.usageLogRepo.Create(ctx, usage); err != nil {
		return err
	}
	return store.MarkLiveCallBilled(ctx, record.CallHash, liveClosedRecordTTL)
}

// StartLiveBillingRecovery uses a fixed-size Redis batch rather than retaining
// disconnected sessions in an in-memory retry queue. Expired calls are included
// so another node can finish a call whose controller process exited.
func (s *OpenAIGatewayService) StartLiveBillingRecovery(ctx context.Context) {
	if _, ok := s.cache.(LiveCallBillingStore); !ok || s.usageBillingRepo == nil {
		return
	}
	s.liveBillingOnce.Do(func() {
		runCtx, cancel := context.WithCancel(ctx)
		s.liveBillingCancel = cancel
		go func() {
			ticker := time.NewTicker(liveLeaseRefreshInterval)
			defer ticker.Stop()
			for {
				s.recoverLiveBilling(runCtx)
				select {
				case <-runCtx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	})
}

func (s *OpenAIGatewayService) recoverLiveBilling(ctx context.Context) {
	store, ok := s.cache.(LiveCallBillingStore)
	if !ok {
		return
	}
	batchCtx, cancel := context.WithTimeout(ctx, liveRedisOperationTimeout)
	records, err := store.ListDueLiveCalls(batchCtx, time.Now(), 32)
	cancel()
	if err != nil {
		logger.LegacyPrintf("service.openai_live", "List pending Live settlements failed: %v", err)
		return
	}
	for _, record := range records {
		if ctx.Err() != nil {
			return
		}
		s.finalizeBillableLiveCall(record)
	}
}
