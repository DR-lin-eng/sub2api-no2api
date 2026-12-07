package gateway

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"strconv"
	"strings"
)

const compositeModelOwnershipCachePrefix = "composite-owner|"

func compositeModelOwnershipCacheKey(groupID int64, model string) string {
	digest := sha256.Sum256([]byte(strings.TrimSpace(model)))
	return fmt.Sprintf("%s%d|%x", compositeModelOwnershipCachePrefix, groupID, digest)
}

func compositeOwnershipQueryPlatforms() []string {
	return domain.ConcretePlatformIDs()
}

// resolveCompositeModelOwnership 基于持久化配置判断一个公开模型由组内哪些平台
// 提供。数据源是 ListModelAvailabilityCandidates（active + schedulable，显式
// 忽略限流/过载/临时不可调度等瞬态状态），能力谓词是统一共享的
// domain.CompositeAccountClaimStrength。结果只取决于持久化配置（不含限流等瞬态状态），
// 按 modelsListCache 的短 TTL 缓存：每个 composite 请求都会解析归属，不能每次查库；
// 配置变更（含 mapping 移除）最多一个 TTL 后生效，与 /v1/models 列表缓存同口径。
//
// 声明强度分层：精确 mapping 命中与受控 native 空映射同为强声明；通配命中仅
// 为弱声明（fallback）。存在强声明平台时仅强声明平台构成池/单平台，完全无强
// 声明才回退通配命中平台集合，避免通配 catch-all 账号与显式声明平台混池。
//
// 返回：0 候选 → 零值（调用方回退 detector / unknown）；1 候选 → 单平台
// （既有语义）；>1 → Matched=true + CandidatePlatforms（去重升序）的池。
func (s *GatewayService) resolveCompositeModelOwnership(ctx context.Context, groupID int64, model string) (routing.CompositeModelOwnership, error) {
	if s == nil {
		return routing.CompositeModelOwnership{}, nil
	}
	generation := s.compositeOwnershipGeneration.Load()
	key := fmt.Sprintf("%d|%s", generation, compositeModelOwnershipCacheKey(groupID, model))
	value, err, _ := s.compositeOwnershipSF.Do(key, func() (any, error) {
		return s.loadCompositeModelOwnership(ctx, groupID, model, generation)
	})
	if err != nil {
		return routing.CompositeModelOwnership{}, err
	}
	ownership, ok := value.(routing.CompositeModelOwnership)
	if !ok {
		return routing.CompositeModelOwnership{}, fmt.Errorf("unexpected composite model ownership result %T", value)
	}
	return cloneCompositeModelOwnership(ownership), nil
}

func (s *GatewayService) loadCompositeModelOwnership(ctx context.Context, groupID int64, model string, generation uint64) (routing.CompositeModelOwnership, error) {
	model = strings.TrimSpace(model)
	if s == nil || s.accountRepo == nil || groupID <= 0 || model == "" {
		return routing.CompositeModelOwnership{}, nil
	}

	cacheKey := compositeModelOwnershipCacheKey(groupID, model)
	if s.modelsListCache != nil {
		if cached, found := s.modelsListCache.Get(cacheKey); found {
			if ownership, ok := cached.(routing.CompositeModelOwnership); ok {
				return cloneCompositeModelOwnership(ownership), nil
			}
		}
	}

	// 归属取决于配置而非运行时健康：限流/临时不可调度不应让同一模型在
	// 「唯一归属」与「歧义」之间来回翻转，否则配置错误只会间歇暴露。
	accounts, err := s.accountRepo.ListModelAvailabilityCandidates(ctx, &groupID, compositeOwnershipQueryPlatforms(), false)
	if err != nil {
		return routing.CompositeModelOwnership{}, err
	}

	strongPlatforms := make(map[string]struct{})
	wildcardPlatforms := make(map[string]struct{})
	ownership := routing.CompositeModelOwnership{}
	for i := range accounts {
		account := &accounts[i]
		platform := strings.TrimSpace(account.Platform)
		if !domain.IsConcretePlatform(platform) {
			continue
		}
		switch domain.CompositeAccountClaimStrength(account, model) {
		case domain.CompositeClaimExplicit:
			strongPlatforms[platform] = struct{}{}
			// OpenAI 网关族的 OAuth / setup-token 凭据只能走 OpenAI 网关：歧义请求
			// 落到默认 Anthropic handler 时会把这些凭据送进不匹配的协议管线。
			ownership.OpenAIGatewayOAuthClaimed = ownership.OpenAIGatewayOAuthClaimed ||
				(account.IsOAuth() && domain.UsesOpenAIGateway(platform))
		case domain.CompositeClaimWildcard:
			wildcardPlatforms[platform] = struct{}{}
		}
	}

	claimedPlatforms := strongPlatforms
	requiredStrength := domain.CompositeClaimExplicit
	if len(claimedPlatforms) == 0 {
		claimedPlatforms = wildcardPlatforms
		requiredStrength = domain.CompositeClaimWildcard
	}

	if len(claimedPlatforms) > 0 {
		ownership.RequiredClaimStrength = requiredStrength
	}
	switch len(claimedPlatforms) {
	case 1:
		for platform := range claimedPlatforms {
			ownership.TargetPlatform = platform
		}
		ownership.Matched = true
	default:
		if len(claimedPlatforms) > 1 {
			candidates := make([]string, 0, len(claimedPlatforms))
			for platform := range claimedPlatforms {
				candidates = append(candidates, platform)
			}
			ownership.Matched = true
			ownership.CandidatePlatforms = routing.NormalizeCompositeCandidatePlatforms(candidates)
		}
	}
	if s.modelsListCache != nil {
		if generation == s.compositeOwnershipGeneration.Load() && len(model) <= 512 && s.modelsListCache.ItemCount() < 1024 {
			s.modelsListCache.Set(cacheKey, cloneCompositeModelOwnership(ownership), s.modelsListCacheTTL)
		}
	}
	return ownership, nil
}

// cloneCompositeModelOwnership 复制候选平台切片：缓存值与调用方互不共享底层数组。
func cloneCompositeModelOwnership(ownership routing.CompositeModelOwnership) routing.CompositeModelOwnership {
	ownership.CandidatePlatforms = append([]string(nil), ownership.CandidatePlatforms...)
	return ownership
}

func (s *GatewayService) invalidateCompositeModelOwnershipCache(groupID *int64) {
	s.compositeOwnershipGeneration.Add(1)
	for key := range s.modelsListCache.Items() {
		if !strings.HasPrefix(key, compositeModelOwnershipCachePrefix) {
			continue
		}
		if groupID == nil {
			s.modelsListCache.Delete(key)
			continue
		}
		parts := strings.SplitN(strings.TrimPrefix(key, compositeModelOwnershipCachePrefix), "|", 2)
		if len(parts) != 2 {
			continue
		}
		cachedGroupID, err := strconv.ParseInt(parts[0], 10, 64)
		if err == nil && cachedGroupID == *groupID {
			s.modelsListCache.Delete(key)
		}
	}
}
