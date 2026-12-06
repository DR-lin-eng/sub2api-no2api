# Audit Log

管理面操作审计的异步批量写入、分页、脱敏和保留期清理。`audit_log*` 维护队列与退出落盘；审计队列仍沿用原有容量、批次和丢弃计数。保留期通过 `AuditRetentionSettings` 读取，写入策略不用于用量结算。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/auditlog/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
