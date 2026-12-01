package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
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

const sessionSlotLeaseReleaseTimeout = 2 * time.Second

// SessionSlotLeases 记录一次网关请求在各账号上新建的会话注册租约。
// 只在 gateway.session_limit_release_on_failure 开启时由调度路径填充。
type SessionSlotLeases struct {
	mu      sync.Mutex
	token   string
	session string
	leases  map[int64]struct{}
}

type sessionSlotLeasesCtxKey struct{}

// NewSessionSlotLeases 为一次请求创建租约集合；每个请求一个唯一 token。
func NewSessionSlotLeases() *SessionSlotLeases {
	return &SessionSlotLeases{token: uuid.NewString(), leases: make(map[int64]struct{})}
}

// WithSessionSlotLeases 把租约集合挂到 context，供 checkAndRegisterSession 使用。
func WithSessionSlotLeases(ctx context.Context, leases *SessionSlotLeases) context.Context {
	if leases == nil {
		return ctx
	}
	return context.WithValue(ctx, sessionSlotLeasesCtxKey{}, leases)
}

func sessionSlotLeasesFromContext(ctx context.Context) *SessionSlotLeases {
	if ctx == nil {
		return nil
	}
	leases, _ := ctx.Value(sessionSlotLeasesCtxKey{}).(*SessionSlotLeases)
	return leases
}

func (l *SessionSlotLeases) record(accountID int64, sessionID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.session = sessionID
	l.leases[accountID] = struct{}{}
}

func (l *SessionSlotLeases) take(accountID int64) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.leases[accountID]; !ok {
		return "", false
	}
	delete(l.leases, accountID)
	return l.session, true
}

func (l *SessionSlotLeases) takeAll() (string, []int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ids := make([]int64, 0, len(l.leases))
	for id := range l.leases {
		ids = append(ids, id)
	}
	l.leases = make(map[int64]struct{})
	return l.session, ids
}

// Forget 放弃全部释放权（请求已被上游服务，会话保持空闲超时语义）。
func (l *SessionSlotLeases) Forget() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.leases = make(map[int64]struct{})
	l.mu.Unlock()
}

// SessionLimitReleaseOnFailureEnabled 返回是否启用失败请求的会话槽租约释放。
func (s *GatewayService) SessionLimitReleaseOnFailureEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	if _, ok := s.sessionLimitCache.(SessionLimitLeaseCache); !ok {
		return false
	}
	return s.cfg.Gateway.SessionLimitReleaseOnFailure
}

// ReleaseSessionSlotLease 释放本请求在 accountID 上新建的会话注册（转发失败、换号时调用）。
// 只有租约仍匹配时才删除；其他请求已经注册/刷新同一会话时保持不变。
func (s *GatewayService) ReleaseSessionSlotLease(leases *SessionSlotLeases, accountID int64) {
	if leases == nil {
		return
	}
	session, ok := leases.take(accountID)
	if !ok {
		return
	}
	s.releaseSessionSlotLease(leases.token, session, accountID)
}

// ReleaseAllSessionSlotLeases 释放本请求持有的全部会话注册租约（请求最终失败时调用）。
func (s *GatewayService) ReleaseAllSessionSlotLeases(leases *SessionSlotLeases) {
	if leases == nil {
		return
	}
	session, ids := leases.takeAll()
	for _, id := range ids {
		s.releaseSessionSlotLease(leases.token, session, id)
	}
}

func (s *GatewayService) releaseSessionSlotLease(token, session string, accountID int64) {
	cache, ok := s.sessionLimitCache.(SessionLimitLeaseCache)
	if !ok || session == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sessionSlotLeaseReleaseTimeout)
	defer cancel()
	if _, err := cache.ReleaseSessionLease(ctx, accountID, session, token); err != nil {
		slog.Debug("session_limit.lease_release_failed", "account_id", accountID, "error", err)
	}
}
