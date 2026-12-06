package auditlog

import "github.com/google/wire"

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// ProvideAuditLogService 创建操作审计日志服务并启动异步写入与保留期清理协程。
// 停止逻辑挂在 cmd/server 的 provideCleanup。
func ProvideAuditLogService(repo ports.AuditLogRepository, settingService AuditRetentionSettings) *AuditLogService {
	svc := NewAuditLogService(repo, settingService)
	svc.Start()
	return svc
}

var ProviderSet = wire.NewSet(ProvideAuditLogService)
