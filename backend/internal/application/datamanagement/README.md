# Data Management

本机数据管理 agent 的 gRPC/Unix socket 协调、健康、备份和恢复任务查询。`data_management*` 维护协议边界与超时，不直接访问 repository。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/datamanagement/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
