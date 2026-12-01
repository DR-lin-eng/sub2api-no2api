package service

import (
	"context"
	"errors"
	"log/slog"
)

// antigravityCompatCommittedNoContentError reports a compat stream that
// committed HTTP 200 with a pre-content keepalive and then ended, timed out or
// failed without any content. The response can no longer fail over.
type antigravityCompatCommittedNoContentError struct {
	msg string
	err error
}

func newAntigravityCompatCommittedNoContentError(msg string, cause error) error {
	return &antigravityCompatCommittedNoContentError{msg: msg, err: cause}
}

func (e *antigravityCompatCommittedNoContentError) Error() string {
	if e.err != nil {
		return e.msg + ": " + e.err.Error()
	}
	return e.msg
}

func (e *antigravityCompatCommittedNoContentError) Unwrap() error { return e.err }

// IsAntigravityCompatCommittedNoContent reports whether err is a committed
// compat stream that produced no content.
func IsAntigravityCompatCommittedNoContent(err error) bool {
	var target *antigravityCompatCommittedNoContentError
	return errors.As(err, &target)
}

// StickySessionCompareAndDeleteCache atomically deletes a sticky binding only
// while it still points at accountID, so a binding rebound by a concurrent
// request is never removed.
type StickySessionCompareAndDeleteCache interface {
	DeleteSessionAccountIDIfBound(ctx context.Context, groupID int64, sessionHash string, accountID int64) (bool, error)
}

// ReleaseStickySessionAfterCommittedNoContent releases this session's sticky
// account after a committed no-content compat stream so the client's retry is
// scheduled afresh. Only this session is affected; the account is not cooled
// or excluded. Caches without compare-and-delete keep the binding rather than
// racing a Get followed by an unconditional Delete.
func (s *GatewayService) ReleaseStickySessionAfterCommittedNoContent(ctx context.Context, groupID *int64, sessionHash string, accountID int64, err error) bool {
	if s == nil || sessionHash == "" || accountID <= 0 || s.cache == nil || !IsAntigravityCompatCommittedNoContent(err) {
		return false
	}
	cas, ok := s.cache.(StickySessionCompareAndDeleteCache)
	if !ok {
		return false
	}
	gid := derefGroupID(groupID)
	released, delErr := cas.DeleteSessionAccountIDIfBound(ctx, gid, sessionHash, accountID)
	if delErr != nil {
		slog.Warn("antigravity_compat_sticky_release_failed", "group_id", gid, "account_id", accountID, "error", delErr)
		return false
	}
	if released {
		slog.Info("antigravity_compat_sticky_released", "group_id", gid, "account_id", accountID, "reason", err.Error())
	}
	return released
}
