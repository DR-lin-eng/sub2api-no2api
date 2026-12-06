# User Attributes

用户属性定义、校验、显示顺序和属性值更新。`user_attribute*` 维护实现；属性值对象与仓储契约分别在 `internal/domain` 和 `internal/ports`。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/userattrs/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
