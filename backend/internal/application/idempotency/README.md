# Idempotency

负责请求去重、失败重试、处理锁续期、系统操作锁、结果回放、观测与过期清理。记录和状态值在 domain，仓储契约在 ports。

`ProviderSet` 保留协调器全局安装和清理任务的原启动顺序。`Repository` 仅为已有的 fence 协调操作提供同一个持久化端口，不暴露内部字段，也不新增数据库访问。

共享测试仓库位于 `internal/testutil`，只依赖 domain/ports。

验证：`go test -race -tags=unit ./internal/application/idempotency/...`。
