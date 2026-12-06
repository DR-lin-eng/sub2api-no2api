package supportchat

import "github.com/google/wire"

import (
	"database/sql"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/chat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
)

// ProvideSupportChatRetentionService creates the retention worker even when
// support chat is currently disabled so an existing retention policy keeps
// applying. Worker-only nodes own periodic maintenance in distributed mode.
func ProvideSupportChatRetentionService(
	chatService *chat.Service,
	settingService SupportChatRetentionPolicy,
	lockCache leaderlock.LeaderLockCache,
	db *sql.DB,
	cfg *config.Config,
) *SupportChatRetentionService {
	svc := NewSupportChatRetentionService(chatService, settingService)
	svc.SetLeaderLock(lockCache, db)
	if cfg == nil || cfg.Deployment.WorkerEnabledResolved() {
		svc.Start()
	}
	return svc
}

var ProviderSet = wire.NewSet(NewSupportChatTransferService, ProvideSupportChatRetentionService)
