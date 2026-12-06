package ports

import (
	"context"
	"time"
)

// SessionLimitLeaseCache 是 SessionLimitCache 的可选扩展：为“本请求新建的会话注册”
// 发放租约 token，释放时只在 token 仍匹配（期间没有其他请求注册/刷新同一会话）时
// 才删除会话，避免按 session hash 无条件删除误清并行成功请求的会话槽。
type SessionLimitLeaseCache interface {
	// RegisterSessionLease 与 RegisterSession 语义相同；created=true 表示本次新建了会话
	// 并以 leaseToken 记录释放权。会话已存在时会撤销旧租约（另一个请求开始依赖它）。
	RegisterSessionLease(ctx context.Context, accountID int64, sessionUUID string, maxSessions int, idleTimeout time.Duration, leaseToken string) (allowed bool, created bool, err error)
	// ReleaseSessionLease 仅在租约 token 仍匹配时删除会话注册（compare-and-delete，幂等）。
	ReleaseSessionLease(ctx context.Context, accountID int64, sessionUUID string, leaseToken string) (released bool, err error)
}
