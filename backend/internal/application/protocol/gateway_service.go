package protocol

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func ShortSessionHash(sessionHash string) string {
	if sessionHash == "" {
		return ""
	}
	if len(sessionHash) <= 8 {
		return sessionHash
	}
	return sessionHash[:8]
}

// derefGroupID safely dereferences *int64 to int64, returning 0 if nil
func DerefGroupID(groupID *int64) int64 {
	if groupID == nil {
		return 0
	}
	return *groupID
}

// shouldClearStickySessionWithContext 检查账号是否处于不可调度状态，需要清理粘性会话绑定。
// 委托 IsSchedulable() 判断账号级可调度性（状态、配额、过载、限流等），
// 额外检查模型级限流。
//
// shouldClearStickySessionWithContext checks if an account is in an unschedulable state
// and the sticky session binding should be cleared.
// Delegates to IsSchedulable() for account-level checks, plus model-level rate limiting.
func ShouldClearStickySessionWithContext(ctx context.Context, account *domain.Account, requestedModel string) bool {
	if account == nil {
		return false
	}
	if !account.IsSchedulableWithContext(ctx) {
		return true
	}
	if remaining := account.GetRateLimitRemainingTimeWithContext(ctx, requestedModel); remaining > 0 {
		return true
	}
	return false
}
