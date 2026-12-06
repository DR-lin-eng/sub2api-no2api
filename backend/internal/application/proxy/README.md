# Proxy

本包拥有代理 CRUD、到期扫描和自动代理池健康探测。`wire.go` 与 `proxy_health_wire.go` 保留原服务的启动、锁注入和扫描顺序；探测结果、并发数与失败阈值维持原逻辑。

代理实体、状态常量和备用代理链解析在 `internal/domain`；仓储、探测器与延迟缓存契约在 `internal/ports`。健康与到期服务仅通过 `ProxyAssignmentSettingsReader` 读取代理池设置，可选设置在构造器或 setter 边界规范化 typed nil。

管理端强制分配与设置更新仍属于管理员用例，通过同一事务能力操作代理池。不要把探测、账号重平衡与持久化责任并入通用网络工具。

验证：在 `backend/` 运行 `go test -race -tags=unit ./internal/application/proxy/...`，并运行代理仓储集成测试。
