# Model Health

模型广场的被动健康聚合、共享缓存和只读快照。`model_plaza_health*` 持有刷新与窗口状态，监控和广场开关通过消费接口读取。DTO 与 repository/cache 契约位于 `internal/domain`、`internal/ports`。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/modelhealth/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
