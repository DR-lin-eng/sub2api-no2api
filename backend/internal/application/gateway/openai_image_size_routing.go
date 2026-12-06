package gateway

import (
	"context"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// WithOpenAIImageSizeRouting 记录生图请求的尺寸参数，OpenAI 选号据此按账号尺寸档位分流。
func WithOpenAIImageSizeRouting(ctx context.Context, size string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, scheduler.OpenAIImageSizeRoutingCtxKey{}, strings.TrimSpace(size))
}

// openAIImageSizeRoutingUsesPreference 报告 ctx 记录的生图尺寸是否按偏好层级逐层选号（未传、auto 或无法识别的尺寸）。
func openAIImageSizeRoutingUsesPreference(ctx context.Context) bool {
	size, ok := scheduler.OpenAIImageSizeRoutingFromContext(ctx)
	if !ok {
		return false
	}
	_, explicit := domain.ClassifyImageBillingTier(size)
	return !explicit
}

// bindOpenAIImageSizeSpilloverAccount 处理溢出轮次抢到槽位的选号结果的会话粘性绑定：会话仍绑定在首轮选号前的
// 账号 initialAccountID 上时保留该绑定，溢出选中的账号只服务本次请求；首轮选号前没有绑定，或绑定已在选号过程中
// 被清除、改写时，绑定选中的账号。选号结果带利润门时由 handler 在终检通过后绑定，会话保留守护父账号绑定时不改写，
// 这两种情况这里都不绑定。
func (s *OpenAIGatewayService) bindOpenAIImageSizeSpilloverAccount(ctx context.Context, groupID *int64, sessionHash string, initialAccountID int64, selection *scheduler.AccountSelectionResult) {
	if strings.TrimSpace(sessionHash) == "" || selection == nil || selection.Account == nil || selection.Account.ID <= 0 {
		return
	}
	if selection.ProfitGateActive() || scheduler.GatewayProfitControlGateActive(ctx) || openAIStickyFailoverPreservationEnabled(ctx) {
		return
	}
	if initialAccountID > 0 {
		if current, err := s.GetStickySessionAccountID(ctx, groupID, sessionHash); err == nil && current == initialAccountID {
			return
		}
	}
	_ = s.BindStickySession(ctx, groupID, sessionHash, selection.Account.ID)
}

// OpenAIImageSizeTierUnsupported 报告分组内持久可调度、支持该模型且具备所需端点与生图能力的
// OpenAI 账号是否都不允许 size 所属档位，并返回该档位。查询绕过调度快照、忽略限流冷却等临时状态；
// 尺寸无法识别、分组内没有满足模型与能力的账号或查询失败时返回 false。
func (s *OpenAIGatewayService) OpenAIImageSizeTierUnsupported(
	ctx context.Context,
	groupID *int64,
	requestedModel string,
	size string,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
) (string, bool) {
	if candidates, routed := domain.ApiKeyGroupRoutingCandidates(ctx, groupID); routed {
		unsupportedTier := ""
		for _, candidate := range candidates {
			id := candidate.GroupID
			tier, unsupported := s.openAIImageSizeTierUnsupportedInGroup(ctx, &id, requestedModel, size, requiredCapability, requiredImageCapability)
			if !unsupported {
				return "", false
			}
			unsupportedTier = tier
		}
		return unsupportedTier, unsupportedTier != ""
	}
	return s.openAIImageSizeTierUnsupportedInGroup(ctx, groupID, requestedModel, size, requiredCapability, requiredImageCapability)
}

func (s *OpenAIGatewayService) openAIImageSizeTierUnsupportedInGroup(
	ctx context.Context,
	groupID *int64,
	requestedModel string,
	size string,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
) (string, bool) {
	tier, ok := domain.ClassifyImageBillingTier(size)
	if !ok || s == nil || s.accountRepo == nil {
		return "", false
	}
	requestedModel = strings.TrimSpace(requestedModel)
	queryGroupID := groupID
	includeGrouped := false
	if s.cfg.UsesSharedSimpleModePool() {
		queryGroupID = nil
		includeGrouped = true
	}
	accounts, err := s.accountRepo.ListModelAvailabilityCandidates(ctx, queryGroupID, []string{domain.PlatformOpenAI}, includeGrouped)
	if err != nil {
		return "", false
	}
	hasModelSupport := false
	for i := range accounts {
		if requestedModel != "" && !accounts[i].IsModelSupported(requestedModel) {
			continue
		}
		if !scheduler.AccountSupportsOpenAICapabilities(&accounts[i], requiredCapability, requiredImageCapability) {
			continue
		}
		hasModelSupport = true
		if accounts[i].SupportsOpenAIImageSizeTier(tier) {
			return "", false
		}
	}
	return tier, hasModelSupport
}

// OpenAIImageSizeTierUnsupportedMessage 是分组缺少某尺寸档位账号时返回给客户端的错误信息。
func OpenAIImageSizeTierUnsupportedMessage(size string, tier string) string {
	return fmt.Sprintf("Image size %q (%s tier) is not supported by any account in this group", strings.TrimSpace(size), tier)
}

// OpenAIResponsesImageRequestSize 返回 Responses 请求生图工具声明的尺寸，工具未声明时取顶层 size。
func OpenAIResponsesImageRequestSize(body []byte) string {
	cfg, _ := resolveOpenAIResponsesImageBillingConfigDetailedFromBody(body, "")
	return cfg.InputSize
}

func (s *OpenAIGatewayService) selectAccountWithSchedulerBySize(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredTransport domain.OpenAIUpstreamTransport,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
) (*scheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	var initialStickyAccountID int64
	if strings.TrimSpace(sessionHash) != "" && openAIImageSizeRoutingUsesPreference(ctx) {
		if accountID, err := s.GetStickySessionAccountID(ctx, groupID, sessionHash); err == nil {
			initialStickyAccountID = accountID
		}
	}
	return scheduler.SelectOpenAIAccountByImageSizePasses(ctx, func(passCtx context.Context) (*scheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
		passCtx = scheduler.WithOpenAIImageSizeStickyAccount(passCtx, initialStickyAccountID)
		selection, decision, err := s.selectAccountWithSchedulerOnce(passCtx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
		if err == nil && selection != nil && selection.Acquired && scheduler.OpenAIImageSizeSpilloverPass(passCtx) {
			s.bindOpenAIImageSizeSpilloverAccount(passCtx, groupID, sessionHash, initialStickyAccountID, selection)
		}
		return selection, decision, err
	})
}
