# Edge Configuration

Cloudflare 入口保护设置的加密持久化、校验和运行快照发布。`cloudflare_ingress_settings*` 保持原设置版本和敏感字段返回规则；控制器是 `internal/ports` 契约，基础设施拥有外部同步实现。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/edgeconfig/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
