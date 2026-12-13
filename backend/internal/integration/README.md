# Integration Tests

跨 application、infrastructure 和外部依赖边界的集成测试。测试通过 build tag 控制，不包含生产实现。

运行：`go test -tags=integration ./internal/integration/...`。需要 PostgreSQL/Redis 的用例应使用 Testcontainers 并确保清理资源。

使用 SQLite 或内存 Redis 的跨层用例通过 `go test -tags=unit ./internal/integration` 运行。HTTP 和 WebSocket 传输测试使用进程内 DNS、CONNECT 和 TLS 服务，保留域名、证书与目标地址校验，可在断网的 Linux 容器中重复运行。
