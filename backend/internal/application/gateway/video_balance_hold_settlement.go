package gateway

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

func (s *OpenAIGatewayService) MultimodalVideoCapture(ctx context.Context, c *gin.Context, account *domain.Account, record *domain.BalanceHoldRecord, seconds int, completionTokens int) (*domain.VideoBalanceCapture, error) {
	apiKey := gatewayprotocol.GetAPIKeyFromContext(c)
	if apiKey == nil || apiKey.ID != record.APIKeyID || apiKey.UserID != record.UserID {
		return nil, appbilling.ErrBalanceHoldFailed.WithCause(fmt.Errorf("video settlement owner mismatch"))
	}
	if seconds <= 0 {
		seconds = record.DurationSeconds
	}
	// Retain the duration authorized when the task was submitted, even
	// after the selected account or its mapping changes.
	requestedSeconds := domain.NormalizeVideoBillingDurationSecondsOrDefault(record.DurationSeconds)
	if record.DurationSeconds > domain.VideoBillingMaxDurationSeconds {
		requestedSeconds = min(record.DurationSeconds, domain.ThirdPartyVideoMaxDurationSeconds)
	}
	seconds = min(max(seconds, 1), max(requestedSeconds, domain.VideoBillingMaxDurationSeconds))
	// Per-request video prices are independent of generated duration. Older
	// holds have an empty BillingMode and retain the original capped ratio.
	ratio := 1.0
	switch record.BillingMode {
	case string(domain.BillingModePerRequest):
	case string(domain.BillingModeToken):
		ratio = MultimodalVideoTokenSettlementRatio(record, completionTokens)
	default:
		ratio = math.Min(1, float64(seconds)/float64(requestedSeconds))
	}
	amount := math.Min(record.HoldAmount, domain.QuantizeUsageBillingAmount(record.HoldAmount*ratio))
	total := domain.QuantizeUsageBillingAmount(record.BaseAmount * ratio)
	if total == 0 && amount > 0 {
		total = amount // Read compatibility for preview records without a snapshot.
	}
	accountRate := 1.0
	accountType := domain.AccountTypeAPIKey
	if account != nil {
		if account.ID != record.AccountID {
			return nil, appbilling.ErrBalanceHoldFailed.WithCause(fmt.Errorf("video settlement account mismatch"))
		}
		accountRate, accountType = account.BillingRateMultiplier(), account.Type
	}
	billingMode, resolution := string(domain.BillingModeVideo), record.Resolution
	if record.BillingMode != "" {
		billingMode = record.BillingMode
	}
	inbound, upstream := "/v1/videos/generations", "/v1/videos/generations"
	if c != nil && c.Request != nil && c.Request.URL != nil {
		inbound = c.Request.URL.Path
	}
	if actual := strings.TrimSpace(GetActualOpenAIUpstreamEndpoint(c)); actual != "" {
		upstream = actual
	}
	durationMs := int(time.Since(record.CreatedAt).Milliseconds())
	if record.CreatedAt.IsZero() || durationMs <= 0 {
		durationMs = seconds * 1000
	}
	groupID := record.GroupID
	log := &domain.UsageLog{
		UserID: record.UserID, APIKeyID: record.APIKeyID, AccountID: record.AccountID,
		GroupID: &groupID, RequestID: record.UpstreamRequestID, Model: record.Model,
		RequestedModel: record.Model, InboundEndpoint: &inbound, UpstreamEndpoint: &upstream,
		VideoCount: 1, VideoResolution: &resolution, VideoDurationSeconds: &seconds,
		ImageOutputCost: total, TotalCost: total, ActualCost: amount,
		RateMultiplier: record.RateMultiplier, AccountRateMultiplier: &accountRate,
		BillingType: domain.BillingTypeBalance, RequestType: domain.RequestTypeSync, BillingMode: &billingMode,
		DurationMs: &durationMs, SessionID: optionalSessionID(ExtractClientSessionID(c)), CreatedAt: time.Now(),
	}
	if groupID <= 0 {
		log.GroupID = nil
	}
	if record.BillingMode == string(domain.BillingModeToken) {
		log.OutputTokens = completionTokens
		log.ImageOutputCost, log.OutputCost = 0, total
	}
	if account != nil && groupID > 0 {
		appbilling.ApplyAccountStatsCost(ctx, log, s.channelService, s.billingService,
			account.ID, groupID, account.GetMappedModel(record.Model), record.Model,
			domain.UsageTokens{OutputTokens: log.OutputTokens}, total, log.CreatedAt)
	}
	cmd := &domain.UsageBillingCommand{
		RequestID: appbilling.BalanceCaptureRequestID(record.HoldKey), APIKeyID: record.APIKeyID,
		UserID: record.UserID, AccountID: record.AccountID, GroupID: record.GroupID,
		AccountType: accountType, Model: record.Model, BillingType: domain.BillingTypeBalance,
		APIKeyAuthCacheKey: appbilling.HashAPIKeyAuthCacheKey(apiKey.Key), MediaType: "video",
	}
	if apiKey.Quota > 0 {
		cmd.APIKeyQuotaCost = amount
	}
	if apiKey.HasRateLimits() {
		cmd.APIKeyRateLimitCost = amount
	}
	if account != nil && account.SupportsAccountQuota() && account.HasAnyQuotaLimit() {
		accountCost := total
		if log.AccountStatsCost != nil {
			accountCost = *log.AccountStatsCost
		}
		cmd.AccountQuotaCost = domain.QuantizeUsageBillingAmount(accountCost * accountRate)
		cmd.AccountQuotaHasDailyLimit = account.GetQuotaDailyLimit() > 0
		cmd.AccountQuotaHasWeeklyLimit = account.GetQuotaWeeklyLimit() > 0
	}
	platform := QuotaPlatform(ctx, apiKey)
	if platform == domain.PlatformComposite || platform == "" {
		platform = domain.PlatformMultimodal
	}
	if s.billingCacheService != nil && s.billingCacheService.HasUserPlatformQuotaLimit(ctx, record.UserID, platform) {
		cmd.QuotaPlatform, cmd.UserPlatformQuotaCost = platform, amount
	}
	return &domain.VideoBalanceCapture{HoldKey: record.HoldKey, Billing: cmd, UsageLog: log}, nil
}
