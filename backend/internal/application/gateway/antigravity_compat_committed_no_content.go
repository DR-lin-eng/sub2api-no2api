package gateway

import (
	"context"
	"log/slog"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// ReleaseStickySessionAfterCommittedNoContent releases this session's sticky
// account after a committed no-content compat stream so the client's retry is
// scheduled afresh. Only this session is affected; the account is not cooled
// or excluded. Caches without compare-and-delete keep the binding rather than
// racing a Get followed by an unconditional Delete.
func (s *GatewayService) ReleaseStickySessionAfterCommittedNoContent(ctx context.Context, groupID *int64, sessionHash string, accountID int64, err error) bool {
	if s == nil || sessionHash == "" || accountID <= 0 || s.cache == nil || !antigravityupstream.IsAntigravityCompatCommittedNoContent(err) {
		return false
	}
	cas, ok := s.cache.(ports.StickySessionCompareAndDeleteCache)
	if !ok {
		return false
	}
	gid := gatewayprotocol.DerefGroupID(groupID)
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
