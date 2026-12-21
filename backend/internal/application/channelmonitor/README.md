# Channel Monitor

负责渠道监控配置、主动探测、被动可用率聚合、用户可见范围、排名、请求模板和后台调度。模型、仓储契约和测试跟随本包。

`ChannelLookup`、`ChannelMonitorGroupRepository`、`RuntimeSettingsReader` 和 `ChannelMonitorViewerPolicyReader` 是消费方端口。设置服务通过 Wire 注入；本包不依赖兼容层 `application/service`。定时清理仍由 Ops 调用 `RunDailyMaintenance`。

`wire.go` 导出完整 `ProviderSet`；启动前先连接调度回调，退出由启动层停止 runner。旧调用由 `application/service/channelmonitor_alias.go` 兼容。

验证：`go test -race -tags=unit ./internal/application/channelmonitor/...`。

`channel_monitor_runner.go` 在本机任务池接纳检测后申请 Redis 周期租约，避免新进程在同一周期重复探测。管理员改动后的首次强制检测仍受执行锁约束。
