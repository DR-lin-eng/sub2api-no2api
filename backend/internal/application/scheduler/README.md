# Scheduler

持有账号候选评分、Top-K 与加权排序、粘性会话选择、利润准入状态、并发槽位、优先级准入、CPA/Live/WS 租约、错误限流和调度快照。账号快照、退休分组、写入 epoch、outbox 水位与后台重建由同一 SchedulerSnapshotService 管理。

账号选择只通过候选读取、粘性会话、策略快照、流恢复和槽位五个消费方接口调用网关策略。构造器复用原仓储、快照、并发服务及统计对象，不复制计数器、锁、重试预算或释放回调。AccountSelectionResult 的利润门与粘性命中状态保持私有；请求内的评分计划仅公开用于检查的值字段，并排除 JSON/YAML 序列化。

仓储与缓存接口归 ports，写入令牌、分组租约、引擎状态和调度请求值归 domain。高级调度配置继续读取 settings 的同一共享缓存。wire.go 导出 ProviderSet，按原时机启动并发清理、限流和快照后台工作。

测试：在 backend 目录运行 `go test -race -tags=unit ./internal/application/scheduler/...`。网关组合测试继续验证真实候选重查、分组迁移、并发释放和身份亲和。

`openai_quota_auto_reset.go` 按独立窗口检查自动兑换阈值，并通过小接口发送有界通知；不导入提供方服务、不在候选过滤中访问数据库或上游。原普通暂停规则和无显式容量冷却时的重试预算继续生效。
