# Dashboard

管理仪表盘查询、缓存、聚合快照、历史回填和保留期维护。`dashboard_service*`、`dashboard_snapshot*` 和 `dashboard_aggregation*` 分别维护查询与后台作业。定时注册通过 `DashboardRecurringScheduler` 接入原时间轮实例，原锁与窗口规则保持不变。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/dashboard/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
