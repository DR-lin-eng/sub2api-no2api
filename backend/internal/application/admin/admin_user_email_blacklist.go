package admin

import (
	"context"
	"fmt"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

// MaxBatchDisableUsers 是单次批量禁用的用户数上限。
const MaxBatchDisableUsers = 1000

// EmailAliasProbeKey 把探针拼成仓储层比对用的 "本地部分@域名" 键（两侧均已去点）。
func EmailAliasProbeKey(probe EmailAliasProbe) string {
	return probe.Local + "@" + probe.Domain
}

// FindActiveUsersByBlacklistedEmails 返回收件箱身份命中给定邮箱的未禁用普通用户；
// 格式不合法的邮箱忽略。
func (s *adminServiceImpl) FindActiveUsersByBlacklistedEmails(ctx context.Context, emails []string) ([]domain.User, error) {
	repo, ok := s.userRepo.(ports.UserEmailBlacklistRepository)
	if !ok {
		return nil, identity.ErrServiceUnavailable
	}

	normalized := make([]string, 0, len(emails))
	for _, raw := range emails {
		if email, valid := appsettings.NormalizeRegistrationEmailBlacklistEntry(raw); valid {
			normalized = append(normalized, email)
		}
	}
	identities := appsettings.RegistrationEmailBlacklistIdentities(normalized)
	if len(identities) == 0 {
		return []domain.User{}, nil
	}

	keySet := make(map[string]struct{}, 2*len(normalized))
	keys := make([]string, 0, 2*len(normalized))
	for _, email := range normalized {
		for _, probe := range EmailAliasDedupProbes(email) {
			key := EmailAliasProbeKey(probe)
			if _, dup := keySet[key]; dup {
				continue
			}
			keySet[key] = struct{}{}
			keys = append(keys, key)
		}
	}

	candidates, err := repo.ListActiveUsersByEmailAliasProbeKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	matched := make([]domain.User, 0, len(candidates))
	for _, candidate := range candidates {
		if _, hit := identities[appsettings.NormalizeEmailForAliasDedup(candidate.Email)]; hit {
			matched = append(matched, candidate)
		}
	}
	return matched, nil
}

// BatchDisableUsers 批量禁用普通用户（管理员与已禁用用户跳过），返回实际禁用的人数。
func (s *adminServiceImpl) BatchDisableUsers(ctx context.Context, userIDs []int64) (int, error) {
	cleaned := make([]int64, 0, len(userIDs))
	seen := make(map[int64]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if userID <= 0 {
			continue
		}
		if _, dup := seen[userID]; dup {
			continue
		}
		seen[userID] = struct{}{}
		cleaned = append(cleaned, userID)
	}
	if len(cleaned) == 0 {
		return 0, nil
	}
	if len(cleaned) > MaxBatchDisableUsers {
		return 0, fmt.Errorf("user_ids cannot exceed %d", MaxBatchDisableUsers)
	}

	repo, ok := s.userRepo.(ports.UserEmailBlacklistRepository)
	if !ok {
		return 0, identity.ErrServiceUnavailable
	}
	disabled, err := repo.BatchDisableUsers(ctx, cleaned)
	if err != nil {
		return 0, err
	}
	if s.authCacheInvalidator != nil {
		// 状态已落库，缓存失效不随请求取消中断，否则未清到的用户在缓存 TTL 内仍能用 API Key。
		invalidateCtx := context.WithoutCancel(ctx)
		for _, userID := range disabled {
			s.authCacheInvalidator.InvalidateAuthCacheByUserID(invalidateCtx, userID)
		}
	}
	logger.LegacyPrintf("service.admin", "audit: batch disable users requested=%d disabled=%d", len(cleaned), len(disabled))
	return len(disabled), nil
}
