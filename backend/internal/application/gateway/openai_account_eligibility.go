package gateway

import (
	"context"
	"log/slog"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// isOpenAICompatibleAccountEligibleForRequest 判断 OpenAI 兼容账号是否满足本次请求的调度条件。
// 检查内容包括：平台匹配、账号可用性、quota 自动暂停、spark 路由限制、模型支持及端点能力。
//
// 注意：对 spark 影子账号，调用方还须额外调用 parentHealthyForShadow(account, lookup)
// 检查母账号凭据可用性；该检查未内置于本函数，以避免注入 DB 依赖。
func IsOpenAICompatibleAccountEligibleForRequest(ctx context.Context, account *domain.Account, platform string, requestedModel string, requireCompact bool, requiredCapability domain.OpenAIEndpointCapability) bool {
	platform = appscheduler.NormalizeOpenAICompatiblePlatform(platform)
	if account == nil || !codexContinuationSchedulingMatches(ctx, account) || !routing.CompositeSchedulingPlatformMatchesAccount(ctx, account, platform) || !account.IsOpenAICompatible() || !account.IsSchedulableForModelWithContext(ctx, requestedModel) {
		return false
	}
	if appscheduler.ShouldAutoPauseOllamaAccountByQuota(ctx, account) {
		return false
	}
	if !openAIPrivacyAllows(ctx, account) {
		return false
	}
	if vetoed, _ := appscheduler.OpenAIImageSizeVetoReason(ctx, account); vetoed {
		return false
	}
	if vetoed, _ := appscheduler.ProfitControlVetoReason(ctx, account); vetoed {
		return false
	}
	if account.IsOpenAI() {
		if paused, reason := appscheduler.ShouldAutoPauseOpenAIAccountByQuota(ctx, account); paused {
			// Debug level: this fires per-candidate on the scheduling hot path, so Info
			// would amplify into log spam once several accounts cross the threshold.
			slog.Debug("account_auto_paused_by_quota",
				"account_id", account.ID,
				"window", reason.Window,
				"threshold", reason.Threshold,
				"utilization", reason.Utilization,
			)
			return false
		}
	}
	if account.IsGrok() {
		if paused, reason := ShouldAutoPauseGrokAccountByQuota(account); paused {
			slog.Debug("grok_account_auto_paused_by_quota",
				"account_id", account.ID,
				"window", reason.Window,
				"threshold", reason.Threshold,
				"utilization", reason.Utilization,
			)
			return false
		}
	}
	if !routing.CompositeSchedulingModelClaimAllowed(ctx, account, requestedModel) {
		return false
	}
	if requestedModel != "" && !domain.SupportsOpenAIRequestModel(account, requestedModel, appscheduler.OpenAIRequestModelForSupport(ctx, requestedModel), requireCompact) {
		return false
	}
	if account.IsGrok() && requiredCapability == domain.OpenAIEndpointCapabilityGrokMediaGeneration {
		eligible, reason := account.GrokMediaGenerationEligibility()
		if !eligible {
			slog.Debug("grok_media_account_ineligible", "account_id", account.ID, "reason", reason)
			return false
		}
	} else if !account.SupportsOpenAIEndpointCapability(requiredCapability) {
		return false
	}
	if requiredCapability == domain.OpenAIEndpointCapabilityCodexVideoRead {
		scope, _ := openAIVideoSchedulingChannelFromContext(ctx)
		if scope.service.OpenAIVideoCandidateVeto(ctx, scope.groupID, account, appscheduler.OpenAIRequestModelForSupport(ctx, requestedModel)) != "" {
			return false
		}
	}
	if requireCompact && appscheduler.OpenAICompactSupportTier(account) == 0 {
		return false
	}
	return true
}
