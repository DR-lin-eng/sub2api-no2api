# Groups

本包拥有分组 CRUD、容量汇总和按服务器时区的用量日期辅助。`wire.go` 提供独立 ProviderSet，容量服务通过 `GroupConcurrencyReader` 读取原并发对象，同时保留批量投影与逐组回退路径。

共享容量行、请求值、白名单、模型列表、多语言规范化和峰谷价格规则位于 `internal/domain`；仓储与分组复制能力位于 `internal/ports`。管理员分组复制、权限及复杂修改继续由管理员用例编排。

容量查询中的账号筛选、去重、会话/RPM 查询和故障回退保持原行为。测试中的共享仓储替身以普通测试文件保存于各自 owner，公共 testutil 不依赖应用实现。

验证：在 `backend/` 运行 `go test -race -tags=unit ./internal/application/groups/... ./internal/domain/...`，并运行分组仓储集成测试。
