package accounts

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

type CompositeTokenCacheInvalidator struct {
	cache ports.GeminiTokenCache // 统一使用一个缓存接口，通过缓存键前缀区分平台
}

func NewCompositeTokenCacheInvalidator(cache ports.GeminiTokenCache) *CompositeTokenCacheInvalidator {
	return &CompositeTokenCacheInvalidator{
		cache: cache,
	}
}

func (c *CompositeTokenCacheInvalidator) InvalidateToken(ctx context.Context, account *domain.Account) error {
	if c == nil || c.cache == nil || account == nil {
		return nil
	}
	if account.Type != domain.AccountTypeOAuth {
		return nil
	}

	var keysToDelete []string
	accountIDKey := "account:" + strconv.FormatInt(account.ID, 10)

	switch account.Platform {
	case domain.PlatformGemini:
		// Gemini 可能有两种缓存键：project_id 或 account_id
		// 首次获取 token 时可能没有 project_id，之后自动检测到 project_id 后会使用新 key
		// 刷新时需要同时删除两种可能的 key，确保不会遗留旧缓存
		keysToDelete = append(keysToDelete, geminiupstream.GeminiTokenCacheKey(account))
		keysToDelete = append(keysToDelete, "gemini:"+accountIDKey)
	case domain.PlatformAntigravity:
		// Clear the legacy project-scoped key during rolling upgrades, then the
		// account-scoped key used by current builds.
		if projectID := strings.TrimSpace(account.GetCredential("project_id")); projectID != "" {
			keysToDelete = append(keysToDelete, "ag:"+projectID)
		}
		keysToDelete = append(keysToDelete, antigravityupstream.AntigravityTokenCacheKey(account))
	case domain.PlatformOpenAI:
		keysToDelete = append(keysToDelete, domain.OpenAITokenCacheKey(account))
	case domain.PlatformGrok:
		keysToDelete = append(keysToDelete, grokupstream.GrokTokenCacheKey(account))
		keysToDelete = append(keysToDelete, "grok:"+accountIDKey)
	case domain.PlatformAnthropic:
		keysToDelete = append(keysToDelete, domain.ClaudeTokenCacheKey(account))
	default:
		return nil
	}

	// 删除所有可能的缓存键（去重后）
	seen := make(map[string]bool)
	for _, key := range keysToDelete {
		if seen[key] {
			continue
		}
		seen[key] = true
		if err := c.cache.DeleteAccessToken(ctx, key); err != nil {
			slog.Warn("token_cache_delete_failed", "key", key, "account_id", account.ID, "error", err)
		}
	}

	return nil
}
