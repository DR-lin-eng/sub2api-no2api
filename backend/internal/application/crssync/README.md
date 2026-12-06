# CRS Sync

CRS 导出预览、账号导入、凭据合并、上游 OAuth 刷新和代理自动分配协调。`crs_sync*` 维护流程；Claude/OpenAI/Gemini OAuth 和代理设置通过消费接口接入，仓储端口使用 `internal/ports`。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/crssync/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
