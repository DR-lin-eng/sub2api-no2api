package antigravity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
)

// AntigravityQuotaFetcher 从 Antigravity API 获取额度
type AntigravityQuotaFetcher struct {
	proxyRepo ports.ProxyRepository
	cfg       *config.Config
}

// NewAntigravityQuotaFetcher 创建 AntigravityQuotaFetcher
func NewAntigravityQuotaFetcher(proxyRepo ports.ProxyRepository, cfg *config.Config) *AntigravityQuotaFetcher {
	return &AntigravityQuotaFetcher{proxyRepo: proxyRepo, cfg: cfg}
}

// CanFetch 检查是否可以获取此账户的额度
func (f *AntigravityQuotaFetcher) CanFetch(account *domain.Account) bool {
	if account.Platform != domain.PlatformAntigravity {
		return false
	}
	accessToken := account.GetCredential("access_token")
	return accessToken != ""
}

// FetchQuota 获取 Antigravity 账户额度信息
func (f *AntigravityQuotaFetcher) FetchQuota(ctx context.Context, account *domain.Account, proxyURL string) (*domain.QuotaResult, error) {
	accessToken := account.GetCredential("access_token")
	projectID := account.GetCredential("project_id")

	ctx = accounttransport.WithAccountEgressProxyContext(ctx, account, proxyURL, f.cfg)
	client, err := accounttransport.NewAntigravityClient(ctx, proxyURL)
	if err != nil {
		return nil, fmt.Errorf("create antigravity client failed: %w", err)
	}

	baseURL := ResolveAntigravityForwardBaseURL(account)
	if baseURL == "" {
		return nil, errors.New("no antigravity base url configured")
	}

	// Query the same endpoint that receives forwarded requests for this account (daily for
	// paid tiers, prod otherwise), because Google accounts quota separately per endpoint.
	modelsResp, modelsRaw, err := client.FetchAvailableModelsFromURL(ctx, baseURL, accessToken, projectID, gatewayprotocol.ResolveModelsListReadLimit(f.cfg))
	if err != nil {
		// 403 Forbidden: 不报错，返回 is_forbidden 标记
		var forbiddenErr *antigravity.ForbiddenError
		if errors.As(err, &forbiddenErr) {
			now := time.Now()
			fbType := gatewayprotocol.ClassifyForbiddenType(forbiddenErr.Body)
			return &domain.QuotaResult{
				UsageInfo: &domain.UsageInfo{
					UpdatedAt:       &now,
					IsForbidden:     true,
					ForbiddenReason: forbiddenErr.Body,
					ForbiddenType:   fbType,
					ValidationURL:   gatewayprotocol.ExtractValidationURL(forbiddenErr.Body),
					NeedsVerify:     fbType == gatewayprotocol.ForbiddenTypeValidation,
					IsBanned:        fbType == gatewayprotocol.ForbiddenTypeViolation,
					ErrorCode:       gatewayprotocol.ErrorCodeForbidden,
				},
			}, nil
		}
		return nil, err
	}

	// 调用 LoadCodeAssist 获取订阅等级和 AI Credits 余额（非关键路径，失败不影响主流程）
	tierRaw, tierNormalized, loadResp := f.fetchSubscriptionTier(ctx, client, accessToken)

	// 转换为 UsageInfo
	usageInfo := f.buildUsageInfo(modelsResp, tierRaw, tierNormalized, loadResp)

	// The per-group 5-hour and weekly windows. Not on the critical path: without them the
	// per-model figures above are shown as before.
	summaryCtx, cancelSummary := context.WithTimeout(ctx, 2*time.Second)
	defer cancelSummary()
	if summary, err := client.RetrieveUserQuotaSummaryFromURL(summaryCtx, baseURL, accessToken, projectID); err != nil {
		slog.Warn("failed to fetch antigravity quota summary", "account_id", account.ID, "error", err)
	} else {
		usageInfo.AntigravityQuotaGroups = buildAntigravityQuotaGroups(summary)
	}

	return &domain.QuotaResult{
		UsageInfo: usageInfo,
		Raw:       modelsRaw,
	}, nil
}

// fetchSubscriptionTier 获取账号订阅等级，失败返回空字符串。
// 同时返回 LoadCodeAssistResponse，以便提取 AI Credits 余额。
func (f *AntigravityQuotaFetcher) fetchSubscriptionTier(ctx context.Context, client *antigravity.Client, accessToken string) (raw, normalized string, loadResp *antigravity.LoadCodeAssistResponse) {
	loadResp, _, err := client.LoadCodeAssist(ctx, accessToken)
	if err != nil {
		slog.Warn("failed to fetch subscription tier", "error", err)
		return "", "", nil
	}
	if loadResp == nil {
		return "", "", nil
	}

	raw = loadResp.GetTier() // 已有方法：paidTier > currentTier
	normalized = normalizeTier(raw)
	return raw, normalized, loadResp
}

// normalizeTier 将原始 tier 字符串归一化为 FREE/PLUS/PRO/ULTRA/UNKNOWN
func normalizeTier(raw string) string {
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	switch {
	case strings.Contains(lower, "ultra"):
		return "ULTRA"
	case strings.Contains(lower, "pro"):
		return "PRO"
	case strings.Contains(lower, "plus"):
		return "PLUS"
	case strings.Contains(lower, "free"):
		return "FREE"
	default:
		return "UNKNOWN"
	}
}

// buildUsageInfo 将 API 响应转换为 UsageInfo。
func (f *AntigravityQuotaFetcher) buildUsageInfo(modelsResp *antigravity.FetchAvailableModelsResponse, tierRaw, tierNormalized string, loadResp *antigravity.LoadCodeAssistResponse) *domain.UsageInfo {
	now := time.Now()
	info := &domain.UsageInfo{
		UpdatedAt:               &now,
		AntigravityQuota:        make(map[string]*domain.AntigravityModelQuota),
		AntigravityQuotaDetails: make(map[string]*domain.AntigravityModelDetail),
		SubscriptionTier:        tierNormalized,
		SubscriptionTierRaw:     tierRaw,
	}

	// 遍历所有模型，填充 AntigravityQuota 和 AntigravityQuotaDetails
	for modelName, modelInfo := range modelsResp.Models {
		if modelInfo.QuotaInfo == nil {
			continue
		}

		// remainingFraction 是剩余比例 (0.0-1.0)，转换为使用率百分比
		utilization := math.Min(math.Max((1.0-modelInfo.QuotaInfo.RemainingFraction)*100, 0), 100)

		info.AntigravityQuota[modelName] = &domain.AntigravityModelQuota{
			Utilization: utilization,
			ResetTime:   modelInfo.QuotaInfo.ResetTime,
		}

		// 填充模型详细能力信息
		detail := &domain.AntigravityModelDetail{
			DisplayName:        modelInfo.DisplayName,
			SupportsImages:     modelInfo.SupportsImages,
			SupportsThinking:   modelInfo.SupportsThinking,
			ThinkingBudget:     modelInfo.ThinkingBudget,
			Recommended:        modelInfo.Recommended,
			MaxTokens:          modelInfo.MaxTokens,
			MaxOutputTokens:    modelInfo.MaxOutputTokens,
			SupportedMimeTypes: modelInfo.SupportedMimeTypes,
		}
		info.AntigravityQuotaDetails[modelName] = detail
	}

	// 废弃模型转发规则
	if len(modelsResp.DeprecatedModelIDs) > 0 {
		info.ModelForwardingRules = make(map[string]string, len(modelsResp.DeprecatedModelIDs))
		for oldID, deprecated := range modelsResp.DeprecatedModelIDs {
			info.ModelForwardingRules[oldID] = deprecated.NewModelID
		}
	}

	// 同时设置 FiveHour 用于兼容展示（取主要模型）
	priorityModels := []string{"claude-sonnet-4-20250514", "claude-sonnet-4", "gemini-2.5-pro"}
	for _, modelName := range priorityModels {
		if modelInfo, ok := modelsResp.Models[modelName]; ok && modelInfo.QuotaInfo != nil {
			utilization := (1.0 - modelInfo.QuotaInfo.RemainingFraction) * 100
			progress := &domain.UsageProgress{
				Utilization: utilization,
			}
			if modelInfo.QuotaInfo.ResetTime != "" {
				if resetTime, err := time.Parse(time.RFC3339, modelInfo.QuotaInfo.ResetTime); err == nil {
					progress.ResetsAt = &resetTime
					progress.RemainingSeconds = int(time.Until(resetTime).Seconds())
				}
			}
			info.FiveHour = progress
			break
		}
	}

	if loadResp != nil {
		for _, credit := range loadResp.GetAvailableCredits() {
			info.AICredits = append(info.AICredits, domain.AICredit{
				CreditType:     credit.CreditType,
				Amount:         credit.GetAmount(),
				MinimumBalance: credit.GetMinimumAmount(),
			})
		}
	}

	return info
}

// buildAntigravityQuotaGroups turns a quota summary into display groups, each with its
// windows ordered 5h then weekly. Returns nil when there is nothing to show.
func buildAntigravityQuotaGroups(summary *antigravity.QuotaSummaryResponse) []*domain.AntigravityQuotaGroup {
	if summary == nil {
		return nil
	}
	windowOrder := map[string]int{"5h": 0, "weekly": 1}
	var groups []*domain.AntigravityQuotaGroup
	for _, group := range summary.Groups {
		if len(group.Buckets) == 0 {
			continue
		}
		out := &domain.AntigravityQuotaGroup{Name: group.DisplayName, Description: group.Description}
		for _, bucket := range group.Buckets {
			if out.Key == "" {
				if i := strings.LastIndex(bucket.BucketID, "-"); i > 0 {
					out.Key = bucket.BucketID[:i]
				}
			}
			used := (1.0 - bucket.RemainingFraction) * 100
			if used < 0 {
				used = 0
			}
			if used > 100 {
				used = 100
			}
			window := &domain.AntigravityQuotaWindow{Window: bucket.Window, Utilization: used}
			if bucket.ResetTime != "" {
				if resetAt, err := time.Parse(time.RFC3339, bucket.ResetTime); err == nil {
					window.ResetsAt = &resetAt
				}
			}
			out.Windows = append(out.Windows, window)
		}
		sort.SliceStable(out.Windows, func(i, j int) bool {
			oi, iok := windowOrder[out.Windows[i].Window]
			oj, jok := windowOrder[out.Windows[j].Window]
			if !iok {
				oi = len(windowOrder)
			}
			if !jok {
				oj = len(windowOrder)
			}
			return oi < oj
		})
		groups = append(groups, out)
	}
	return groups
}

// GetProxyURL 获取账户的代理 URL
func (f *AntigravityQuotaFetcher) GetProxyURL(ctx context.Context, account *domain.Account) string {
	if account.ProxyID == nil || f.proxyRepo == nil {
		return ""
	}
	proxy, err := f.proxyRepo.GetByID(ctx, *account.ProxyID)
	if err != nil || proxy == nil {
		return ""
	}
	return proxy.URL()
}
