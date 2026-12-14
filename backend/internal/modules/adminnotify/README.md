# 管理员渠道通知

- `config.go` 约束渠道范围、每小时发送分钟、语言、提醒间隔及固定接收方式。
- `report.go` 根据当前快照与每个接收端的投递状态生成变更提醒和小时报告。
- `usecase/service.go` 维护独立设置、接收信息加密与试发，复用既有 SMTP 服务。
- `usecase/worker.go` 在网关节点汇集账号欠费信号，在后台节点按租约读取最新状态，按接收端分别发送与重试。退出由服务器装配层调用 Stop。
- [存储实现](../../infrastructure/repository/admin_notification_store.go) 与 [HTTP 推送](../../infrastructure/repository/admin_notification_push.go) 通过小接口注入。

从 `backend/` 运行 `go test -race -tags=unit ./internal/modules/adminnotify/...`。数据库与 Redis 验证入口为 `TestAdminNotificationChannelsMonitorsAndRedis`。适用范围和运行边界见 [管理员渠道通知](../../../../docs/ADMIN_NOTIFICATIONS.md)。
