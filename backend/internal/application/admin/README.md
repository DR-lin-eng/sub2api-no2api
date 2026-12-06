# Admin

拥有管理端用户、账号、分组、代理和权限资源范围用例。`admin_account*`、`admin_group*`、`admin_user*`、`admin_proxy*` 与 `proxy_auto_assignment*` 维护对应操作和事务边界，`AdminService` 保留原公共方法集。

计费缓存、设置和 composite 路由解析通过本包定义的消费方接口接入。仓储及缓存端口位于 `internal/ports`；Wire 将接口绑定到原有实例。私有实现与测试共同留在本包，不向兼容门面开放可变状态。

`wire.go` 提供 ProviderSet。在 `backend/` 执行 `go test -race -tags=unit ./internal/application/admin/...`。
