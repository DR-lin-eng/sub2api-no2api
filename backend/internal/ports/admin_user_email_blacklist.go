package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// UserEmailBlacklistRepository 是精确邮箱黑名单关联已注册用户所需的仓储能力。
type UserEmailBlacklistRepository interface {
	// ListActiveUsersByEmailAliasProbeKeys 返回未删除、状态为 active、非管理员且邮箱折叠后
	// 命中任一 EmailAliasProbeKey 的用户。结果会过度匹配，调用方需按收件箱身份复核。
	ListActiveUsersByEmailAliasProbeKeys(ctx context.Context, keys []string) ([]domain.User, error)
	// BatchDisableUsers 把未删除、非管理员且尚未禁用的用户置为 disabled，并在同一事务内吊销这些用户的
	// 全部 MCP 授权，返回实际变更的用户 ID。
	BatchDisableUsers(ctx context.Context, userIDs []int64) ([]int64, error)
}
