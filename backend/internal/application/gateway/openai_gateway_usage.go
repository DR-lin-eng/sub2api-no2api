package gateway

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"

	"go.uber.org/zap"
)

// OpenAIRecordUsageInput input for recording usage
type OpenAIRecordUsageInput struct {
	Result             *domain.OpenAIForwardResult
	VideoQuote         *appbilling.CostBreakdown // Submission-time quote for non-hold media billing.
	APIKey             *domain.APIKey
	User               *domain.User
	Account            *domain.Account
	Subscription       *domain.UserSubscription
	InboundEndpoint    string
	UpstreamEndpoint   string
	UserAgent          string // 请求的 User-Agent
	IPAddress          string // 请求的客户端 IP 地址
	SessionID          string // 客户端显式会话标识（session_id / X-Session-Id 等请求头），仅用于用量行会话关联
	RequestPayloadHash string
	APIKeyService      appbilling.APIKeyQuotaUpdater
	QuotaPlatform      string // user×platform quota platform resolved by the handler before async billing.
	PricingAt          time.Time
	// CyberBlocked 为 true 时把该用量行标记为 cyber（request_type=cyber），计费逻辑不变。
	CyberBlocked bool
	// NativeCompactionV2 is captured by the Responses handler from stream=true
	// plus compaction_trigger; it does not replace the request type.
	NativeCompactionV2 bool
	appbilling.ChannelUsageFields
}

// CyberPolicyUsageInput 是 cyber 拒绝、未走正常 RecordUsage 的请求记录用量的入参。
// 用量按上游真实 token 计费，与 WS cyber 及正常请求口径一致（InputTokens/OutputTokens
// 取自上游 response.failed 报告的 usage，即 mark.UpstreamInTok/OutTok）。
type CyberPolicyUsageInput struct {
	ReasoningTokens *int
	APIKey          *domain.APIKey
	Account         *domain.Account
	Subscription    *domain.UserSubscription
	RequestID       string
	Model           string
	Stream          bool
	InputTokens     int
	OutputTokens    int
	// 渠道归因与请求级 meta，使 cyber 计费行与正常 RecordUsage 行口径一致
	// （否则 cyber 行 channel_id 等为空，渠道维度统计会遗漏 cyber 命中）。
	InboundEndpoint    string
	UpstreamEndpoint   string
	UserAgent          string
	IPAddress          string
	SessionID          string
	RequestPayloadHash string
	APIKeyService      appbilling.APIKeyQuotaUpdater
	NativeCompactionV2 bool
	appbilling.ChannelUsageFields
}

// RecordCyberPolicyUsageLog 为被上游 cyber_policy 拒绝、未走正常 RecordUsage 的请求
// （HTTP forward 返回错误路径）记录用量并按上游真实 token 计费，使其与 WS cyber 路径、
// 与正常请求的计费口径统一（不再是 tokens=0 免费行）。token 取自上游 response.failed
// 报告的 usage（非流式直接拒通常为 0，cost 随之为 0）。复用 RecordUsage 完成成本计算、
// 扣费与用量行写入（request_type=cyber 由 CyberBlocked 置位）。仅 forward 返回错误的
// 路径由 handler 调用，避免与成功路径的正常 RecordUsage 重复。
func (s *OpenAIGatewayService) RecordCyberPolicyUsageLog(ctx context.Context, in CyberPolicyUsageInput) {
	if s == nil || in.APIKey == nil || in.APIKey.User == nil || in.Account == nil || strings.TrimSpace(in.Model) == "" {
		return
	}
	result := &domain.OpenAIForwardResult{
		RequestID: in.RequestID,
		Model:     in.Model,
		Stream:    in.Stream,
		Usage: domain.OpenAIUsage{
			InputTokens:     in.InputTokens,
			OutputTokens:    in.OutputTokens,
			ReasoningTokens: in.ReasoningTokens,
		},
	}
	if err := s.RecordUsage(ctx, &OpenAIRecordUsageInput{
		Result:             result,
		APIKey:             in.APIKey,
		User:               in.APIKey.User,
		Account:            in.Account,
		Subscription:       in.Subscription,
		InboundEndpoint:    in.InboundEndpoint,
		UpstreamEndpoint:   in.UpstreamEndpoint,
		UserAgent:          in.UserAgent,
		IPAddress:          in.IPAddress,
		SessionID:          in.SessionID,
		RequestPayloadHash: in.RequestPayloadHash,
		APIKeyService:      in.APIKeyService,
		ChannelUsageFields: in.ChannelUsageFields,
		CyberBlocked:       true,
		NativeCompactionV2: in.NativeCompactionV2,
	}); err != nil {
		logger.LegacyPrintf("service.openai_gateway", "cyber usage record failed: request_id=%s err=%v", in.RequestID, err)
	}
}

// ResolveUserGroupRateMultiplier resolves the same cached multiplier used by OpenAI usage billing.
func (s *OpenAIGatewayService) ResolveUserGroupRateMultiplier(ctx context.Context, userID, groupID int64, groupDefaultMultiplier float64) float64 {
	if s == nil {
		return groupDefaultMultiplier
	}
	resolver := s.userGroupRateResolver
	if resolver == nil {
		resolver = appbilling.NewUserGroupRateResolver(nil, nil, ResolveUserGroupRateCacheTTL(s.cfg), nil, "service.openai_gateway")
	}
	return resolver.Resolve(ctx, userID, groupID, groupDefaultMultiplier)
}

type openAIUsagePricingAtKey struct{}

// withOpenAIUsagePricingAt pins channel time pricing and model peak pricing
// to the same instant that account statistics use for this usage record.
func WithOpenAIUsagePricingAt(ctx context.Context, pricingAt time.Time) context.Context {
	if ctx == nil || pricingAt.IsZero() {
		return ctx
	}
	return context.WithValue(ctx, openAIUsagePricingAtKey{}, pricingAt)
}

func OpenAIUsagePricingAtFromContext(ctx context.Context) time.Time {
	if ctx == nil {
		return time.Time{}
	}
	pricingAt, _ := ctx.Value(openAIUsagePricingAtKey{}).(time.Time)
	return pricingAt
}

func openAIUsagePricingAt(input *OpenAIRecordUsageInput) time.Time {
	if input != nil && !input.PricingAt.IsZero() {
		return input.PricingAt
	}
	return timezone.Now()
}

// RecordUsage records usage and deducts balance
func (s *OpenAIGatewayService) RecordUsage(ctx context.Context, input *OpenAIRecordUsageInput) error {
	if input == nil {
		return errors.New("openai usage input is nil")
	}
	result := input.Result
	if result == nil {
		return errors.New("openai usage result is nil")
	}
	if s.rateLimitService != nil && input.Account != nil && input.Account.Platform == domain.PlatformOpenAI {
		gatewayOptionalRateLimitService(s.rateLimitService).ResetOpenAI403Counter(ctx, input.Account.ID)
	}

	ctx = WithOpenAIUsagePricingAt(ctx, openAIUsagePricingAt(input))
	apiKey := input.APIKey
	user := input.User
	account := input.Account
	subscription := input.Subscription
	if !IsVideoUsageResult(result) && !result.ImageBillingSizeLocked {
		ApplyOpenAIImageBillingResolution(result)
	}

	// OpenAI input_tokens 是总输入，包含缓存读取和缓存写入明细。
	// 将三类 token 拆成互斥桶，避免缓存写入同时按普通输入和 cache_write 重复计费。
	tokens := result.Usage.BillingUsageTokens()
	actualInputTokens := tokens.InputTokens

	// Get rate multiplier
	multiplier := 1.0
	if s.cfg != nil {
		multiplier = s.cfg.Default.RateMultiplier
	}
	if apiKey.GroupID != nil && apiKey.Group != nil {
		multiplier = appbilling.RateForKey(ctx, apiKey, user.ID, *apiKey.GroupID, apiKey.Group.RateMultiplier, s.ResolveUserGroupRateMultiplier)
	}
	// 默认 token 倍率叠加高峰因子；开启独立生图倍率时，图片 token 与按次图片改用独立倍率。高峰因子按请求时刻现算，
	// 不并入上面的 Resolve，以免污染 user:group 倍率缓存。
	baseMultiplier := multiplier
	multiplier, imageMultiplier := domain.ComputePeakAwareMultipliers(apiKey, baseMultiplier, openAIUsagePricingAt(input))
	videoMultiplier := resolveVideoRateMultiplier(apiKey, baseMultiplier)

	var cost *appbilling.CostBreakdown
	var costResolution openAIRecordUsageCostResolution
	var err error
	billingModel := appbilling.ForwardResultBillingModel(result.Model, result.UpstreamModel)
	if result.BillingModel != "" {
		billingModel = strings.TrimSpace(result.BillingModel)
	}
	if input.BillingModelSource == domain.BillingModelSourceChannelMapped && input.ChannelMappedModel != "" && input.ChannelMappedModel != input.OriginalModel {
		billingModel = input.ChannelMappedModel
	}
	if input.BillingModelSource == domain.BillingModelSourceRequested && input.OriginalModel != "" {
		billingModel = input.OriginalModel
	}
	billingModels := usageBillingModelCandidates(
		billingModel,
		result.BillingModel,
		input.ChannelMappedModel,
		input.OriginalModel,
		result.UpstreamModel,
		result.Model,
	)
	isVideoUsage := IsVideoUsageResult(result)
	billingAccount := account
	if account.IsShadow() {
		billingAccount, err = gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account)
		if err != nil {
			return err
		}
	}
	billingServiceTier := s.openAISettlementTier(billingAccount, result)
	if turns := result.TurnUsages; len(turns) > 0 {
		billingServiceTier = turns[len(turns)-1].ServiceTier
	}
	serviceTier := ""
	if billingServiceTier != nil {
		serviceTier = strings.TrimSpace(*billingServiceTier)
	}
	longContextBillingEnabled := accountLongContextBillingEnabled(billingAccount)
	modelLongContextExempt := s.subscriptionLongContextExempt(billingAccount, result)
	if isVideoUsage && input.VideoQuote != nil && account.IsMultimodal() {
		snapshot := *input.VideoQuote
		costResolution = openAIRecordUsageCostResolution{Cost: &snapshot, BillingModel: billingModel}
	} else {
		costResolution, err = s.CalculateOpenAIRecordUsageCostWithResolution(
			ctx,
			result,
			apiKey,
			billingModels,
			multiplier,
			imageMultiplier,
			videoMultiplier,
			baseMultiplier,
			tokens,
			serviceTier,
			longContextBillingEnabled,
			modelLongContextExempt,
		)
	}
	tokenPricingResolved := err == nil
	if costResolution.Cost != nil {
		cost = costResolution.Cost
	}
	if err != nil {
		if !isUsagePricingUnavailableError(err) {
			return err
		}
		logger.L().With(
			zap.String("component", "service.openai_gateway"),
			zap.Strings("billing_models", billingModels),
			zap.String("requested_model", input.OriginalModel),
			zap.String("mapped_model", input.ChannelMappedModel),
			zap.String("upstream_model", result.UpstreamModel),
			zap.Int64("api_key_id", apiKey.ID),
			zap.Int64("account_id", account.ID),
		).Warn("openai_usage.pricing_missing_record_zero_cost", zap.Error(err))
		cost = &appbilling.CostBreakdown{BillingMode: string(domain.BillingModeToken)}
	}
	// Use the actual successful baseline candidate and its already-resolved
	// pricing source. The first candidate can be unpriced while a later candidate
	// carries an administrator-defined channel price, so first-candidate inference
	// could otherwise bypass that price.
	adoptedResponseModel := ""
	var adoptedResponsePricing *domain.ResolvedPricing
	if costResolution.Cost != nil {
		if responseModel := ResponseModelBillingDeclaration(
			input.BillingModelSource,
			result.UpstreamResponseModel,
			result.UpstreamResponseModelConflict,
			result.ImageCount > 0 || result.VideoCount > 0 || result.WebSearchCalls > 0 || result.GrokVoiceUnits > 0,
		); responseModel != "" && !strings.EqualFold(responseModel, strings.TrimSpace(costResolution.BillingModel)) {
			responsePricing := s.resolveOpenAIBillingPricing(ctx, responseModel, apiKey)
			if responseModelPricingIdentified(responsePricing, s.billingService, responseModel) {
				responseCost, usedResponsePricing, responseErr := s.calculateResultTokenCost(
					ctx, result,
					apiKey,
					responseModel,
					multiplier,
					nil,
					tokens,
					serviceTier,
					openAIBillingReasoningEffort(result),
					longContextBillingEnabled,
					modelLongContextExempt,
					responsePricing,
				)
				if responseErr == nil && ResponseModelBillingAdoptable(
					cost,
					responseCost,
					pricingResolvedFromChannel(costResolution.Pricing),
					pricingResolvedFromChannel(usedResponsePricing),
				) {
					logResponseModelBillingApplied(
						"service.openai_gateway", account, result.RequestID,
						costResolution.BillingModel, responseModel, cost, responseCost,
					)
					cost = responseCost
					adoptedResponseModel = responseModel
					adoptedResponsePricing = usedResponsePricing
				}
			}
		}
	}

	// Free Fast only changes the customer charge: TotalCost and service_tier
	// keep the upstream tier for accounting, ActualCost uses the Standard tier
	// of the same billing model and resolved pricing.
	if standardResult, free := standardFastTurns(result, apiKey, billingAccount, serviceTier); cost != nil && free {
		var standardCost *appbilling.CostBreakdown
		var standardErr error
		if adoptedResponseModel != "" {
			standardCost, _, standardErr = s.calculateResultTokenCost(
				ctx, standardResult, apiKey, adoptedResponseModel, multiplier, nil, tokens, "", openAIBillingReasoningEffort(result),
				longContextBillingEnabled, modelLongContextExempt, adoptedResponsePricing,
			)
		} else {
			var standard openAIRecordUsageCostResolution
			standard, standardErr = s.CalculateOpenAIRecordUsageCostWithResolution(
				ctx, standardResult, apiKey, billingModels, multiplier, imageMultiplier, videoMultiplier,
				baseMultiplier, tokens, "", longContextBillingEnabled, modelLongContextExempt,
			)
			standardCost = standard.Cost
		}
		if standardErr == nil && standardCost != nil {
			cost.ActualCost = standardCost.ActualCost
		}
	}

	cost, err = s.addOpenAIImagesSVGCost(ctx, result, apiKey, cost, multiplier, longContextBillingEnabled)
	if err != nil {
		return err
	}
	// Added last so response-model adoption and Free Fast, which recompute the
	// token cost, cannot drop it. A request whose token price is unknown is
	// recorded at zero cost and is not charged for search either.
	if tokenPricingResolved {
		cost = s.addGrokSearchSurcharge(cost, result, apiKey, baseMultiplier)
		cost = s.addGeminiGroundingSurcharge(cost, result, apiKey, baseMultiplier)
	}

	// Determine billing type
	isSubscriptionBilling := subscription != nil && apiKey.Group != nil && apiKey.Group.IsSubscriptionType()
	billingType := domain.BillingTypeBalance
	if isSubscriptionBilling {
		billingType = domain.BillingTypeSubscription
	}

	// Create usage log
	durationMs := int(result.Duration.Milliseconds())
	accountRateMultiplier := account.BillingRateMultiplier()
	requestID := ResolveUsageBillingRequestID(ctx, result.RequestID)

	// 确定 RequestedModel（渠道映射前的原始模型）
	requestedModel := result.Model
	if input.OriginalModel != "" {
		requestedModel = input.OriginalModel
	}
	sentModel := upstreamSentModel(result.Model, result.UpstreamModel)
	if result.UpstreamResponseModelConflict {
		logger.L().Warn("upstream_response_model_conflict",
			zap.String("platform", account.Platform),
			zap.Int64("account_id", account.ID),
			zap.String("request_id", requestID),
			zap.String("sent_model", sentModel),
			zap.String("selected_response_model", strings.TrimSpace(result.UpstreamResponseModel)),
		)
	}

	usageLog := &domain.UsageLog{
		ReasoningTokens:       result.Usage.ReasoningTokens,
		UserID:                user.ID,
		APIKeyID:              apiKey.ID,
		AccountID:             account.ID,
		RequestID:             requestID,
		Model:                 result.Model,
		RequestedModel:        requestedModel,
		UpstreamModel:         appbilling.UsageSentModel(result.UpstreamModel, result.Model, requestedModel, result.HTTPPassthrough),
		UpstreamResponseModel: appbilling.OptionalTrimmedStringPtr(result.UpstreamResponseModel),
		UpstreamModelMismatch: UpstreamModelMismatch(sentModel, result.UpstreamResponseModel),
		ServiceTier:           billingServiceTier,
		ReasoningEffort:       result.ReasoningEffort,
		RequestedReasoningEffort: requestedReasoningEffortForUsage(
			firstNonNilString(result.RequestedReasoningEffort, RequestedReasoningEffortFromContextForModels(ctx, result.UpstreamModel, result.BillingModel, result.Model)),
			result.ReasoningEffort,
		),
		InboundEndpoint:        appbilling.OptionalTrimmedStringPtr(input.InboundEndpoint),
		UpstreamEndpoint:       appbilling.OptionalTrimmedStringPtr(input.UpstreamEndpoint),
		InputTokens:            actualInputTokens,
		OutputTokens:           result.Usage.OutputTokens,
		CacheCreationTokens:    tokens.CacheCreationTokens,
		CacheCreation5mTokens:  result.Usage.CacheCreation5mTokens,
		CacheCreation1hTokens:  result.Usage.CacheCreation1hTokens,
		CacheCreation30mTokens: result.Usage.CacheCreation30mInputTokens,
		CacheCreation12hTokens: result.Usage.CacheCreation12hInputTokens,
		CacheReadTokens:        result.Usage.CacheReadInputTokens,
		ImageInputTokens:       result.Usage.ImageInputTokens,
		ImageOutputTokens:      result.Usage.ImageOutputTokens,
		ImageCount:             result.ImageCount,
		ImageSize:              appbilling.OptionalTrimmedStringPtr(result.ImageSize),
		ImageInputSize:         appbilling.OptionalTrimmedStringPtr(result.ImageInputSize),
		ImageOutputSize:        appbilling.OptionalTrimmedStringPtr(result.ImageOutputSize),
		ImageSizeSource:        appbilling.OptionalTrimmedStringPtr(result.ImageSizeSource),
		ImageSizeBreakdown:     result.ImageSizeBreakdown,
	}
	addOpenAIImagesSVGUsageToLog(usageLog, result)
	if isVideoUsage {
		usageLog.VideoCount = result.VideoCount
		resolution := domain.NormalizeVideoBillingResolutionOrDefault(result.VideoResolution)
		videoDurationSeconds := domain.NormalizeVideoBillingDurationSecondsOrDefault(result.VideoDurationSeconds)
		if account.IsMultimodal() {
			videoDurationSeconds = domain.NormalizeMultimodalVideoDuration(result.VideoDurationSeconds)
		}
		if result.SeedanceModel != "" {
			resolution, videoDurationSeconds = result.VideoResolution, result.VideoDurationSeconds
		}
		usageLog.VideoResolution = appbilling.OptionalTrimmedStringPtr(resolution)
		usageLog.VideoDurationSeconds = &videoDurationSeconds
	}
	if cost != nil {
		usageLog.InputCost = cost.InputCost
		usageLog.ImageInputCost = cost.ImageInputCost
		usageLog.OutputCost = cost.OutputCost
		usageLog.ImageOutputCost = cost.ImageOutputCost
		usageLog.CacheCreationCost = cost.CacheCreationCost
		usageLog.CacheReadCost = cost.CacheReadCost
		usageLog.TotalCost = cost.TotalCost
		usageLog.ActualCost = cost.ActualCost
		usageLog.LongContextBillingApplied = cost.LongContextBillingApplied
	}
	if isVideoUsage && (result.SeedanceModel != "" || cost == nil || cost.BillingMode != string(domain.BillingModeToken)) {
		usageLog.RateMultiplier = videoMultiplier
	} else if !isVideoUsage && result.ImageCount > 0 && imageUsageHasIndependentRate(apiKey, cost) {
		usageLog.RateMultiplier = imageMultiplier
	} else {
		usageLog.RateMultiplier = multiplier
	}
	usageLog.AccountRateMultiplier = &accountRateMultiplier
	usageLog.BillingType = billingType
	usageLog.Stream = result.Stream
	if input.CyberBlocked {
		usageLog.RequestType = domain.RequestTypeCyberBlocked
	}
	usageLog.OpenAIWSMode = result.OpenAIWSMode
	usageLog.NativeCompactionV2 = input.NativeCompactionV2
	usageLog.UpstreamRequestID = UsageUpstreamRequestIDPtr(account, result.ResponseHeaders, result.OpenAIWSMode)
	usageLog.DurationMs = &durationMs
	usageLog.FirstTokenMs = appbilling.UsageFirstTokenMs(result.FirstTokenMs, result.ImageCount)
	usageLog.OpenAITiming = result.OpenAITiming
	usageLog.CreatedAt = time.Now()
	// 设置渠道信息
	usageLog.ChannelID = appbilling.OptionalInt64Ptr(input.ChannelID)
	usageLog.ModelMappingChain = appbilling.OptionalTrimmedStringPtr(input.ModelMappingChain)
	// 设置计费模式
	if cost != nil && cost.BillingMode != "" {
		billingMode := cost.BillingMode
		usageLog.BillingMode = &billingMode
	} else if isVideoUsage {
		billingMode := string(domain.BillingModeVideo)
		usageLog.BillingMode = &billingMode
	} else if result.ImageCount > 0 {
		billingMode := string(domain.BillingModeImage)
		usageLog.BillingMode = &billingMode
	} else {
		billingMode := string(domain.BillingModeToken)
		usageLog.BillingMode = &billingMode
	}
	// 添加 UserAgent / IPAddress。取副本地址：指向 input 字段会让整个 input（含 Result
	// 及其引用的请求体）随异步写入的 usageLog 一直存活。
	if userAgent := input.UserAgent; userAgent != "" {
		usageLog.UserAgent = &userAgent
	}
	if ipAddress := input.IPAddress; ipAddress != "" {
		usageLog.IPAddress = &ipAddress
	}

	// 添加 SessionID（客户端显式会话标识；缺失/无效时保持 nil）
	usageLog.SessionID = appbilling.OptionalTrimmedStringPtr(input.SessionID)

	if apiKey.GroupID != nil {
		usageLog.GroupID = apiKey.GroupID
	}
	if subscription != nil {
		usageLog.SubscriptionID = &subscription.ID
	}

	// 计算账号统计定价费用（使用最终上游模型匹配自定义规则）
	if apiKey.GroupID != nil {
		appbilling.ApplyAccountStatsCostWithTurns(ctx, result.TurnUsages, usageLog, s.channelService, s.billingService,
			account.ID, *apiKey.GroupID, result.UpstreamModel, result.Model,
			tokens, cost.TotalCost, openAIUsagePricingAt(input), longContextBillingEnabled && !modelLongContextExempt,
		)
	}

	keyRateLimitOnly := appbilling.SimpleModeKeyRateLimitOnly(s.cfg, apiKey)
	if s.cfg != nil && s.cfg.RunMode == config.RunModeSimple && !keyRateLimitOnly {
		appbilling.WriteUsageLogBestEffort(ctx, s.usageLogRepo, usageLog, "service.openai_gateway")
		logger.LegacyPrintf("service.openai_gateway", "[SIMPLE MODE] Usage recorded (not billed): user=%d, tokens=%d", usageLog.UserID, usageLog.TotalTokens())
		s.deferredService.ScheduleLastUsedUpdate(account.ID)
		return nil
	}

	// Async usage billing runs outside the original request context, so it
	// cannot recover ForcePlatform there. Fall back for internal/test callers.
	quotaPlatform := input.QuotaPlatform
	if quotaPlatform == "" {
		quotaPlatform = PlatformFromAPIKey(apiKey)
	}

	billingErr := func() error {
		_, err := ApplyUsageBilling(ctx, requestID, usageLog, &appbilling.PostUsageBillingParams{
			Cost:                  cost,
			AccountStatsCost:      usageLog.AccountStatsCost,
			User:                  user,
			APIKey:                apiKey,
			Account:               account,
			Subscription:          subscription,
			RequestPayloadHash:    ResolveUsageBillingPayloadFingerprint(ctx, input.RequestPayloadHash),
			IsSubscriptionBill:    isSubscriptionBilling && !keyRateLimitOnly,
			AccountRateMultiplier: accountRateMultiplier,
			APIKeyService:         input.APIKeyService,
			Platform:              quotaPlatform,

			SimpleModeKeyRateLimitOnly: keyRateLimitOnly,
		}, s.billingDeps(), s.usageBillingRepo)
		return err
	}()

	if billingErr != nil {
		usageLog.ActualCost = 0
		appbilling.WriteUsageLogBestEffort(ctx, s.usageLogRepo, usageLog, "service.openai_gateway")
		return billingErr
	}
	appbilling.WriteUsageLogBestEffort(ctx, s.usageLogRepo, usageLog, "service.openai_gateway")

	return nil
}

type openAIRecordUsageCostResolution struct {
	Cost         *appbilling.CostBreakdown
	BillingModel string
	Pricing      *domain.ResolvedPricing
}

func (s *OpenAIGatewayService) CalculateOpenAIRecordUsageCostWithResolution(
	ctx context.Context,
	result *domain.OpenAIForwardResult,
	apiKey *domain.APIKey,
	billingModels []string,
	multiplier float64,
	imageMultiplier float64,
	videoMultiplier float64,
	webSearchMultiplier float64,
	tokens domain.UsageTokens,
	serviceTier string,
	longContextBillingEnabled bool,
	modelLongContextExempt bool,
) (openAIRecordUsageCostResolution, error) {
	billingModel := firstUsageBillingModel(billingModels)
	if result != nil && result.GrokVoiceUnits > 0 && PlatformFromAPIKey(apiKey) == domain.PlatformGrok {
		model := result.Model
		if model != "tts" && model != "stt" || math.IsNaN(result.GrokVoiceUnits) || math.IsInf(result.GrokVoiceUnits, 0) {
			return openAIRecordUsageCostResolution{}, errors.New("invalid Grok voice metering")
		}
		if price := s.ResolveOpenAIChannelPricing(ctx, model, apiKey); price != nil && price.Mode == domain.BillingModePerRequest {
			cost, err := s.billingService.CalculateCostUnified(appbilling.CostInput{Ctx: ctx, Model: model, GroupID: apiKey.GroupID, Group: apiKey.Group, UsageUnits: result.GrokVoiceUnits, SizeTier: model, RateMultiplier: multiplier, Resolver: s.resolver, Resolved: price, PricingAt: OpenAIUsagePricingAtFromContext(ctx)})
			return openAIRecordUsageCostResolution{Cost: cost, BillingModel: model, Pricing: price}, err
		}
		total := appbilling.GrokVoiceUnitPrice(model) * result.GrokVoiceUnits
		return openAIRecordUsageCostResolution{BillingModel: model, Cost: &appbilling.CostBreakdown{TotalCost: total, ActualCost: total * math.Max(0, multiplier), BillingMode: string(domain.BillingModePerRequest)}}, nil
	}
	if result != nil && result.WebSearchCalls > 0 {
		// Codex alpha/search 网页搜索按次计费：上游不返回 usage/token 字段，单价只取
		// 分组覆盖价（nil 时默认 0.01 = 官方 $10/1000 次），不参与渠道级模型定价。
		// 倍率与 image/video 按次口径一致：使用不含高峰因子的基础倍率
		//（用户专属 > 分组 rate_multiplier > 系统默认），与分组表单的价格预览承诺一致。
		return openAIRecordUsageCostResolution{
			Cost:         s.billingService.CalculateWebSearchCost(result.WebSearchCalls, appbilling.WebSearchPricePerCallFromAPIKey(apiKey), webSearchMultiplier),
			BillingModel: billingModel,
		}, nil
	}
	if IsVideoUsageResult(result) {
		if resolved := s.ResolveOpenAIChannelPricing(ctx, billingModel, apiKey); domain.IsMultimodal(PlatformFromAPIKey(apiKey)) || resolved == nil || resolved.Mode != domain.BillingModeToken {
			cost, err := s.CalculateOpenAIVideoCost(ctx, billingModel, apiKey, result, videoMultiplier)
			if err != nil {
				return openAIRecordUsageCostResolution{}, fmt.Errorf("calculate video cost for model %s: %w", billingModel, err)
			}
			return openAIRecordUsageCostResolution{
				Cost:         cost,
				BillingModel: billingModel,
			}, nil
		}
	}
	if result != nil && result.ImageCount > 0 {
		// 渠道定价为 token 计费时走 token 路径，否则走图片计费
		if resolved := s.ResolveOpenAIChannelPricing(ctx, billingModel, apiKey); imageCountBillingApplies(apiKey, result.ImageEndpoint) || resolved == nil || resolved.Mode != domain.BillingModeToken {
			cost, err := s.CalculateOpenAIImageCost(ctx, billingModel, apiKey, result, imageMultiplier)
			if err != nil {
				return openAIRecordUsageCostResolution{}, fmt.Errorf("calculate image cost for model %s: %w", billingModel, err)
			}
			return openAIRecordUsageCostResolution{
				Cost:         cost,
				BillingModel: billingModel,
			}, nil
		}
	}
	if len(billingModels) == 0 || billingModel == "" {
		return openAIRecordUsageCostResolution{}, errors.New("openai usage billing model is empty")
	}
	var lastErr error
	var tokenImageMultiplier *float64
	if result != nil && result.ImageCount > 0 && !IsVideoUsageResult(result) {
		tokenImageMultiplier = tokenImageRateMultiplier(apiKey, imageMultiplier)
	}
	for _, candidate := range billingModels {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		cost, resolved, err := s.calculateResultTokenCost(
			ctx, result,
			apiKey,
			candidate,
			multiplier,
			tokenImageMultiplier,
			tokens,
			serviceTier,
			openAIBillingReasoningEffort(result),
			longContextBillingEnabled,
			modelLongContextExempt,
			nil,
		)
		if err == nil {
			return openAIRecordUsageCostResolution{
				Cost:         cost,
				BillingModel: candidate,
				Pricing:      resolved,
			}, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no non-empty billing model candidates")
	}
	return openAIRecordUsageCostResolution{}, fmt.Errorf("calculate OpenAI usage cost failed for billing models %s: %w", strings.Join(billingModels, ","), lastErr)
}

// addGrokSearchSurcharge adds the per-call price of xAI server-side search
// tools on top of the token cost. It uses the base multiplier, like the other
// per-call prices, and never replaces or hides the token cost.
func (s *OpenAIGatewayService) addGrokSearchSurcharge(cost *appbilling.CostBreakdown, result *domain.OpenAIForwardResult, apiKey *domain.APIKey, multiplier float64) *appbilling.CostBreakdown {
	if result == nil || result.SearchCount <= 0 {
		return cost
	}
	search := s.billingService.CalculateSearchCost(result.SearchCount, groupSearchPricePer1kFromAPIKey(apiKey), multiplier)
	if search.TotalCost == 0 && search.ActualCost == 0 {
		return cost
	}
	if cost == nil {
		return search
	}
	cost.TotalCost += search.TotalCost
	cost.ActualCost += search.ActualCost
	return cost
}

func (s *OpenAIGatewayService) addGeminiGroundingSurcharge(cost *appbilling.CostBreakdown, result *domain.OpenAIForwardResult, apiKey *domain.APIKey, multiplier float64) *appbilling.CostBreakdown {
	if result == nil || result.GeminiGroundingQueryCount <= 0 || apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformGemini || apiKey.Group.SearchPricePer1k == nil {
		return cost
	}
	search := s.billingService.CalculateSearchCost(result.GeminiGroundingQueryCount, apiKey.Group.SearchPricePer1k, multiplier)
	if cost == nil {
		return search
	}
	cost.TotalCost += search.TotalCost
	cost.ActualCost += search.ActualCost
	return cost
}

// isVideoUsageResult reports whether the forward result describes a video
// generation. Video handlers are the only producers of VideoCount, so the
// counter alone is authoritative. Gating on model names would misclassify
// non-Grok video models (multimodal seedance/dreamina) as image usage.
func IsVideoUsageResult(result *domain.OpenAIForwardResult) bool {
	return result != nil && result.VideoCount > 0
}

func isUsagePricingUnavailableError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, appbilling.ErrModelPricingUnavailable) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no pricing available") || strings.Contains(msg, "pricing not found")
}

// The account-level switch belongs to OpenAI accounts. Other platforms, most
// notably Grok, are governed by the group switch and their model price card.
func accountLongContextBillingEnabled(account *domain.Account) bool {
	return account == nil || !account.IsOpenAI() || account.IsOpenAILongContextBillingEnabled()
}

func (s *OpenAIGatewayService) calculateOpenAIRecordUsageTokenCost(
	ctx context.Context,
	apiKey *domain.APIKey,
	billingModel string,
	multiplier float64,
	imageMultiplier *float64,
	tokens domain.UsageTokens,
	serviceTier string,
	reasoningEffort string,
	longContextBillingEnabled bool,
	modelLongContextExempt bool,
	resolved *domain.ResolvedPricing,
) (*appbilling.CostBreakdown, *domain.ResolvedPricing, error) {
	if s.resolver != nil && apiKey.Group != nil {
		gid := apiKey.Group.ID
		if resolved == nil {
			resolved = s.resolver.Resolve(ctx, domain.PricingInput{Model: billingModel, GroupID: &gid, Group: apiKey.Group})
		}
		cost, err := s.billingService.CalculateCostUnified(appbilling.CostInput{
			Ctx:                            ctx,
			Model:                          billingModel,
			GroupID:                        &gid,
			Group:                          apiKey.Group,
			Tokens:                         tokens,
			RequestCount:                   1,
			RateMultiplier:                 multiplier,
			ImageRateMultiplier:            imageMultiplier,
			ServiceTier:                    serviceTier,
			ReasoningEffort:                reasoningEffort,
			Resolver:                       s.resolver,
			Resolved:                       resolved,
			LongContextBillingEnabled:      &longContextBillingEnabled,
			DisableModelLongContextPricing: modelLongContextExempt,
			PricingAt:                      OpenAIUsagePricingAtFromContext(ctx),
		})
		return cost, resolved, err
	}
	cost, err := s.billingService.CalculateCostInternalWithPolicy(
		billingModel,
		tokens,
		multiplier,
		imageMultiplier,
		serviceTier,
		nil,
		longContextBillingEnabled && !modelLongContextExempt,
	)
	return cost, nil, err
}

func (s *OpenAIGatewayService) CalculateOpenAIImageCost(
	ctx context.Context,
	billingModel string,
	apiKey *domain.APIKey,
	result *domain.OpenAIForwardResult,
	multiplier float64,
) (*appbilling.CostBreakdown, error) {
	// multimodal 是逐模型定价分组：图片必须命中分组或渠道显式配置的价格，
	// 不允许回落到 CalculateImageCost 内置的默认图片价。
	multimodal := domain.IsMultimodal(PlatformFromAPIKey(apiKey))
	sizeTier := domain.NormalizeImageBillingTierOrDefault(result.ImageSize)
	if multimodal {
		// 尺寸无法映射到计费档位时不能猜 2K：请求没给尺寸且上游也没回传
		// 可解析尺寸时直接报错，避免按错误档位计费。
		tier, ok := domain.ClassifyImageBillingTier(result.ImageSize)
		if !ok {
			return nil, fmt.Errorf("image size cannot be mapped to a billing tier: model=%q size=%q", billingModel, result.ImageSize)
		}
		sizeTier = tier
	}
	resolved := s.ResolveOpenAIChannelPricing(ctx, billingModel, apiKey)
	// 逐模型定价分组必须精确命中当前尺寸档位的价格：
	// 只配了 1K 却请求 2K 时不允许借用 1K 档位或其它档位的价格。
	if multimodal && !imageUnitPriceConfigured(resolved, sizeTier) {
		return nil, fmt.Errorf("image price is not configured: model=%q size=%q", billingModel, sizeTier)
	}
	var cost *appbilling.CostBreakdown
	if resolved != nil && resolved.Source == appbilling.PricingSourceGroup &&
		(resolved.Mode == domain.BillingModePerRequest || resolved.Mode == domain.BillingModeImage) {
		gid := apiKey.Group.ID
		groupCost, err := s.billingService.CalculateCostUnified(appbilling.CostInput{
			Ctx: ctx, Model: billingModel, GroupID: &gid, Group: apiKey.Group,
			Tokens:       domain.UsageTokens{InputTokens: result.Usage.InputTokens, OutputTokens: result.Usage.OutputTokens, ImageOutputTokens: result.Usage.ImageOutputTokens},
			RequestCount: result.ImageCount, SizeTier: sizeTier,
			RateMultiplier: multiplier, Resolver: s.resolver, Resolved: resolved,
		})
		if err == nil {
			cost = groupCost
		} else {
			logger.LegacyPrintf("service.openai_gateway", "Calculate image group cost failed: %v", err)
		}
	}
	groupConfig := appbilling.ImagePriceConfigFromAPIKey(apiKey)
	// multimodal 是逐模型定价分组：分组级 1K/2K/4K 图片价等同于兜底价，
	// 不参与计费，只能命中模型/渠道定价条目里的显式价格。
	if !multimodal {
		if cost == nil && apiKeyHasConfiguredImagePrice(apiKey, sizeTier) {
			cost = s.billingService.CalculateImageCost(billingModel, sizeTier, result.ImageCount, groupConfig, multiplier)
		}
		if cost == nil {
			if refreshed := s.apiKeyWithFreshGroupMediaPricing(ctx, apiKey); refreshed != apiKey {
				apiKey = refreshed
				groupConfig = appbilling.ImagePriceConfigFromAPIKey(apiKey)
				if apiKeyHasConfiguredImagePrice(apiKey, sizeTier) {
					cost = s.billingService.CalculateImageCost(billingModel, sizeTier, result.ImageCount, groupConfig, multiplier)
				}
			}
		}
	}
	if cost == nil && resolved != nil && resolved.Source == appbilling.PricingSourceChannel &&
		(resolved.Mode == domain.BillingModePerRequest || resolved.Mode == domain.BillingModeImage) {
		gid := apiKey.Group.ID
		channelCost, err := s.billingService.CalculateCostUnified(appbilling.CostInput{
			Ctx:            ctx,
			Model:          billingModel,
			GroupID:        &gid,
			Group:          apiKey.Group,
			Tokens:         domain.UsageTokens{InputTokens: result.Usage.InputTokens, OutputTokens: result.Usage.OutputTokens, ImageOutputTokens: result.Usage.ImageOutputTokens},
			RequestCount:   result.ImageCount,
			SizeTier:       sizeTier,
			RateMultiplier: multiplier,
			Resolver:       s.resolver,
			Resolved:       resolved,
		})
		if err == nil {
			cost = channelCost
		} else {
			logger.LegacyPrintf("service.openai_gateway", "Calculate image channel cost failed: %v", err)
		}
	}
	if cost == nil && !multimodal {
		cost = s.billingService.CalculateImageCost(billingModel, sizeTier, result.ImageCount, groupConfig, multiplier)
	}
	// 逐模型定价分组没有命中任何显式价格时直接报错，不做价格猜测。
	if cost == nil || (multimodal && cost.TotalCost <= 0) {
		return nil, fmt.Errorf("image price is not configured: model=%q size=%q", billingModel, sizeTier)
	}
	return cost, nil
}

func (s *OpenAIGatewayService) CalculateOpenAIVideoCost(
	ctx context.Context,
	billingModel string,
	apiKey *domain.APIKey,
	result *domain.OpenAIForwardResult,
	multiplier float64,
) (*appbilling.CostBreakdown, error) {
	videoCount := result.VideoCount
	if videoCount <= 0 {
		videoCount = 1
	}
	tierBilling := s.MultimodalVideoRequestTierBilling(ctx, apiKey, billingModel)
	resolution := domain.NormalizeVideoBillingResolutionOrDefault(result.VideoResolution)
	if tierBilling {
		// Per-request video pricing uses the request resolution as its price key;
		// preserve an unclassifiable value as empty so it cannot fall back to 480p.
		resolution = VideoBillingResolutionTier(result.VideoResolution)
	}
	durationSeconds := domain.NormalizeVideoBillingDurationSecondsOrDefault(result.VideoDurationSeconds)
	resolved := s.ResolveOpenAIChannelPricing(ctx, billingModel, apiKey)
	multimodal := domain.IsMultimodal(PlatformFromAPIKey(apiKey))
	if multimodal || PlatformFromAPIKey(apiKey) == domain.PlatformComposite {
		durationSeconds = domain.NormalizeMultimodalVideoDuration(result.VideoDurationSeconds)
	}
	if multimodal && result.SeedanceModel != "" && !result.ThirdPartyVideo {
		if err := mediaprotocol.ValidateSeedanceSettings(result.SeedanceModel, result.VideoDurationSeconds, result.VideoResolution); err != nil {
			return nil, err
		}
		resolution, durationSeconds = result.VideoResolution, result.VideoDurationSeconds
	}
	if multimodalVideoTokenPricing(resolved, multimodal) || (multimodal && resolved == nil && result.SeedanceModel != "") {
		return s.calculateMultimodalVideoTokenCost(ctx, billingModel, apiKey, result, resolved, multiplier)
	}
	// A multimodal model may explicitly use per-request video pricing. In that
	// mode duration is irrelevant and the request tier must match exactly.
	if resolved != nil && resolved.Mode == domain.BillingModePerRequest && isExplicitAdminPricing(resolved) {
		sizeTier := VideoBillingResolutionTier(result.VideoResolution)
		if result.SeedanceModel != "" && resolution == mediaprotocol.Seedance4K {
			sizeTier = resolution
		}
		if sizeTier == "" {
			return nil, fmt.Errorf("video price is not configured: model=%q resolution=%q: per-request video billing requires a supported resolution",
				billingModel, strings.TrimSpace(result.VideoResolution))
		}
		gid := apiKey.Group.ID
		cost, err := s.billingService.CalculateCostUnified(appbilling.CostInput{
			Ctx: ctx, Model: billingModel, GroupID: &gid, Group: apiKey.Group,
			RequestCount: videoCount, SizeTier: sizeTier,
			RateMultiplier: multiplier, Resolver: s.resolver, Resolved: resolved,
		})
		if err != nil {
			return nil, fmt.Errorf("video price is not configured: model=%q resolution=%q: %w",
				billingModel, strings.TrimSpace(result.VideoResolution), err)
		}
		return cost, nil
	}
	videoPriceConfigured := func(resolved *domain.ResolvedPricing) bool {
		return !multimodal || videoUnitPriceConfigured(resolved, resolution)
	}
	if resolved != nil && resolved.Source == appbilling.PricingSourceGroup && resolved.Mode == domain.BillingModeVideo && videoPriceConfigured(resolved) {
		gid := apiKey.Group.ID
		cost, err := s.billingService.CalculateCostUnified(appbilling.CostInput{
			Ctx: ctx, Model: billingModel, GroupID: &gid, Group: apiKey.Group,
			UsageUnits: float64(videoCount * durationSeconds), SizeTier: resolution,
			RateMultiplier: multiplier, Resolver: s.resolver, Resolved: resolved,
		})
		if err == nil {
			return cost, nil
		}
		logger.LegacyPrintf("service.openai_gateway", "Calculate video group cost failed: %v", err)
	}
	// groupConfig 保留 Platform，让 multimodal 在 CalculateVideoCost 中明确无价，
	// 而不是因为缺少平台信息误落到 Grok 内置每秒价。
	groupConfig := appbilling.VideoPriceConfigFromAPIKey(apiKey)
	if !multimodal {
		if apiKeyHasConfiguredVideoPrice(apiKey, resolution) {
			return s.billingService.CalculateVideoCost(billingModel, resolution, videoCount, durationSeconds, groupConfig, multiplier)
		}
		if refreshed := s.apiKeyWithFreshGroupMediaPricing(ctx, apiKey); refreshed != apiKey {
			apiKey = refreshed
			groupConfig = appbilling.VideoPriceConfigFromAPIKey(apiKey)
			if apiKeyHasConfiguredVideoPrice(apiKey, resolution) {
				return s.billingService.CalculateVideoCost(billingModel, resolution, videoCount, durationSeconds, groupConfig, multiplier)
			}
		}
	}
	// 视频只允许按秒计费：渠道的 per_request / image 定价是按次口径，不能套到视频请求上，
	// 否则 4 秒和 8 秒会收同样的钱。命中不到按秒价时继续向下取分组视频价，
	// 最终仍无价则由 CalculateVideoCost 返回错误，绝不退化成按次收费。
	if resolved != nil && resolved.Source == appbilling.PricingSourceChannel && resolved.Mode == domain.BillingModeVideo && videoPriceConfigured(resolved) {
		gid := apiKey.Group.ID
		cost, err := s.billingService.CalculateCostUnified(appbilling.CostInput{
			Ctx:            ctx,
			Model:          billingModel,
			GroupID:        &gid,
			Group:          apiKey.Group,
			RequestCount:   videoCount,
			UsageUnits:     float64(videoCount * durationSeconds),
			SizeTier:       resolution,
			RateMultiplier: multiplier,
			Resolver:       s.resolver,
			Resolved:       resolved,
		})
		if err == nil {
			cost.BillingMode = string(domain.BillingModeVideo)
			return cost, nil
		}
		logger.LegacyPrintf("service.openai_gateway", "Calculate video channel cost failed: %v", err)
	}

	if tierBilling && resolution == "" {
		return nil, fmt.Errorf("video price is not configured: model=%q resolution=%q: per-request video billing requires a supported resolution",
			billingModel, strings.TrimSpace(result.VideoResolution))
	}
	return s.billingService.CalculateVideoCost(billingModel, resolution, videoCount, durationSeconds, groupConfig, multiplier)
}

// videoUnitPriceConfigured 报告视频定价是否真的为当前分辨率配置了每秒价。
// 视频层级只能按分辨率命中，不像 token 区间那样有上下文回退，因此这里必须显式判断，
// 避免 multimodal 分组的空视频条目被当成 0 元价格放行。
// multimodal 没有“默认价”：只认该分辨率的显式层级价，条目级默认每秒价同样不认。
func videoUnitPriceConfigured(resolved *domain.ResolvedPricing, resolution string) bool {
	if resolved == nil {
		return false
	}
	for _, tier := range resolved.RequestTiers {
		if tier.PerRequestPrice != nil && (VideoResolutionTierMatches(tier.TierLabel, resolution) ||
			(resolution == mediaprotocol.Seedance4K && strings.EqualFold(strings.TrimSpace(tier.TierLabel), resolution))) {
			return true
		}
	}
	return false
}

func (s *OpenAIGatewayService) apiKeyWithFreshGroupMediaPricing(ctx context.Context, apiKey *domain.APIKey) *domain.APIKey {
	if apiKey == nil || apiKey.GroupID == nil || *apiKey.GroupID <= 0 {
		return apiKey
	}
	if !groupMediaPricingLooksIncomplete(apiKey.Group) {
		return apiKey
	}
	if s == nil || s.channelService == nil {
		return apiKey
	}
	group, err := s.channelService.GetGroupByIDLite(ctx, *apiKey.GroupID)
	if err != nil || group == nil {
		return apiKey
	}
	clone := *apiKey
	clone.Group = group
	return &clone
}

// groupMediaPricingLooksIncomplete 判断分组对象是否可能缺失媒体计费字段（例如由不含
// 这些字段的旧快照或手工构造的上下文对象生成）。image/video 独立倍率在数据库中的
// 默认值均为 1.0，正常加载的分组不可能两个倍率同时为 0 且未开启独立倍率、全部媒体
// 价为 nil——只有这种情况才回源查库，避免对未配置覆盖价的分组每条媒体用量都多打一次 DB 查询。
func groupMediaPricingLooksIncomplete(group *domain.Group) bool {
	if group == nil {
		return true
	}
	if group.ImageRateIndependent || group.VideoRateIndependent {
		return false
	}
	if group.ImageRateMultiplier != 0 || group.VideoRateMultiplier != 0 {
		return false
	}
	if len(group.ModelPricing) > 0 || group.LongContextPricingEnabled {
		return false
	}
	return group.ImagePrice1K == nil && group.ImagePrice2K == nil && group.ImagePrice4K == nil && group.ImagePrice8K == nil &&
		group.VideoPrice480P == nil && group.VideoPrice720P == nil && group.VideoPrice1080P == nil
}

func (s *OpenAIGatewayService) resolveOpenAIBillingPricing(ctx context.Context, billingModel string, apiKey *domain.APIKey) *domain.ResolvedPricing {
	if s.resolver == nil || apiKey == nil || apiKey.Group == nil {
		return nil
	}
	gid := apiKey.Group.ID
	return s.resolver.Resolve(ctx, domain.PricingInput{Model: billingModel, GroupID: &gid, Group: apiKey.Group})
}

func (s *OpenAIGatewayService) ResolveOpenAIChannelPricing(ctx context.Context, billingModel string, apiKey *domain.APIKey) *domain.ResolvedPricing {
	resolved := s.resolveOpenAIBillingPricing(ctx, billingModel, apiKey)
	if resolved == nil {
		return nil
	}
	if isExplicitAdminPricing(resolved) {
		return resolved
	}
	return nil
}

// updateCodexUsageSnapshot saves the Codex usage snapshot to account's Extra field
// updateCodexUsageSnapshot 把 /responses 的 x-codex-* 全局头快照写入账号 codex_* Extra。
// ⚠️ 调用方必须排除 spark 影子账号(account.IsShadow()):影子的 codex_* 仅由 QueryUsage
// (/wham/usage bengalfox 道)更新,不能被全局头口径污染(外审第7轮 P1)。本函数仅持 accountID,
// 无法在此自检影子,故守卫前置到各调用点。
func (s *OpenAIGatewayService) updateCodexUsageSnapshot(ctx context.Context, accountID int64, snapshot *gatewayprotocol.OpenAICodexUsageSnapshot) {
	if snapshot == nil {
		return
	}
	if s == nil || s.accountRepo == nil {
		return
	}

	now := time.Now()
	updates := gatewayprotocol.BuildCodexUsageExtraUpdates(snapshot, now)
	if len(updates) == 0 {
		return
	}
	if !s.getCodexSnapshotThrottle().Allow(accountID, now) {
		return
	}
	MaybeRecoverOpenAICodexQuotaModelRateLimits(ctx, s.accountRepo, accountID, updates)

	go func() {
		updateCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.accountRepo.UpdateExtra(updateCtx, accountID, updates)
	}()
}

func (s *OpenAIGatewayService) UpdateCodexUsageSnapshotFromHeaders(ctx context.Context, accountID int64, headers http.Header) {
	if accountID <= 0 || headers == nil {
		return
	}
	if snapshot := gatewayprotocol.ParseCodexRateLimitHeaders(headers); snapshot != nil {
		s.updateCodexUsageSnapshot(ctx, accountID, snapshot)
	}
}
