# Announcement

公告管理、可见性筛选、阅读状态和用户订阅范围。`announcement*` 维护这些用例；共享公告模型在 `internal/domain`，公告与阅读记录仓储在 `internal/ports`。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/announcement/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
