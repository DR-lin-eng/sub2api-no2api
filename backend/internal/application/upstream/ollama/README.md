# Ollama Cloud

Ollama 官方用量页面解析、加密会话设置、按使用活动调度的刷新和有界并发。`ollama_cloud_usage*` 持有各自缓存、锁和刷新状态；持久化用量值对象在 `internal/domain`，设置通过两方法消费接口访问。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/upstream/ollama/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
