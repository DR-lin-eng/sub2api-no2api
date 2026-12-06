package ports

import (
	"context"
	"time"
)

// OpenAIWSStateStore 管理 WSv2 的粘连状态。
// response_id -> account_id and session -> turn_state are shared through Redis
// when available. Connection IDs remain process-local because they reference
// sockets owned by the local connection pool.
type OpenAIWSStateStore interface {
	BindResponseAccount(ctx context.Context, groupID int64, responseID string, accountID int64, ttl time.Duration) error
	GetResponseAccount(ctx context.Context, groupID int64, responseID string) (int64, error)
	DeleteResponseAccount(ctx context.Context, groupID int64, responseID string) error

	BindResponseConn(responseID, connID string, ttl time.Duration)
	GetResponseConn(responseID string) (string, bool)
	DeleteResponseConn(responseID string)

	BindSessionTurnState(ctx context.Context, groupID int64, sessionHash, turnState string, ttl time.Duration) error
	GetSessionTurnState(ctx context.Context, groupID int64, sessionHash string) (string, bool, error)
	DeleteSessionTurnState(ctx context.Context, groupID int64, sessionHash string) error

	BindSessionConn(groupID int64, sessionHash, connID string, ttl time.Duration)
	GetSessionConn(groupID int64, sessionHash string) (string, bool)
	DeleteSessionConn(groupID int64, sessionHash string)
}
