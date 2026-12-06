# Background scheduling and deferred activity

持有标准库后台时间轮及 DeferredService 的账号/API Key 活跃时间合并写入。仓储归 ports。原任务注册、取消、停止、批次刷新和退出顺序不变；队列、时钟和后台运行状态保持私有。

ProviderSet 按原生命周期创建和启动实例。网关只消费 ScheduleLastUsedUpdate，身份服务消费 API Key 调度接口；可靠请求计费继续由 billing 的原结算链路处理。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/background/...`。
